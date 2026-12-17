package webui

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/UnbalancedCat/ipgw-meta/internal/dashboard"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const maxHistoryZip = 128 << 20
const maxHistoryData = 512 << 20

type historyManifest struct {
	Version int    `json:"version"`
	User    string `json:"user"`
	Count   int    `json:"count"`
	Units   string `json:"units"`
	SHA     string `json:"sha256"`
}

const historyUnits = "UTC+8/bytes/CNY-fen/seconds"

func csvText(x string) string {
	if strings.HasPrefix(strings.TrimSpace(x), "=") || strings.HasPrefix(strings.TrimSpace(x), "+") || strings.HasPrefix(strings.TrimSpace(x), "-") || strings.HasPrefix(strings.TrimSpace(x), "@") || strings.ContainsAny(x, "\r\n\t") {
		return "'" + x
	}
	return x
}
func csvInt(n *int64) string {
	if n == nil {
		return ""
	}
	return strconv.FormatInt(*n, 10)
}
func (s *Server) exportHistory(w http.ResponseWriter, x historyAccount, win string, req historyRequest) {
	f := req.Filter
	archive := req.Action == "archive"
	if (!archive && req.Action != "csv" && req.Action != "redacted") || (!validKind(f.Kind) && (!archive || f.Kind != "")) {
		historyError(w, errParams)
		return
	}
	var out bytes.Buffer
	var file *zip.Writer
	var sheet *csv.Writer
	var dest io.Writer
	hash := sha256.New()
	count := 0
	size := 0
	if archive {
		file = zip.NewWriter(&out)
		stream, err := file.Create("records.ndjson")
		if err != nil {
			historyError(w, err)
			return
		}
		dest = io.MultiWriter(stream, hash)
	} else {
		out.WriteString("\ufeff")
		sheet = csv.NewWriter(&out)
		_ = sheet.Write([]string{"类型", "日期", "开始时间", "记录时间", "编号", "IP", "字节", "缴费(分)", "时长(秒)", "费用(分)", "余额(分)", "设备数", "来源"})
	}
	err := s.historyRead(context.Background(), func(tx *sql.Tx) error {
		for _, kind := range kinds {
			if req.Filter.Kind != "" && req.Filter.Kind != kind {
				continue
			}
			f.Kind = kind
			q, args := queryRows(x.ID, win, f)
			rows, e := tx.Query("SELECT data"+q+" ORDER BY stamp,id", args...)
			if e != nil {
				return e
			}
			e = scanRecordRows(rows, func(r historyRow) error {
				count++
				if out.Len() > maxHistoryZip {
					return errParams
				}
				if archive {
					if !normalizeSnapshotUnit(&r) {
						return errInvalidHistory
					}
					line := encoded(r) + "\n"
					size += len(line)
					if size > maxHistoryData {
						return errParams
					}
					_, err := io.WriteString(dest, line)
					return err
				}
				if req.Action == "redacted" {
					r.IP = ""
					r.Number = ""
				}
				traffic, amount := csvInt(&r.Value), ""
				if kind == "recharges" {
					traffic, amount = "", traffic
				}
				return sheet.Write([]string{kind, r.Date, csvText(r.Start), csvText(r.At), csvText(r.Number), csvText(r.IP), traffic, amount, strconv.FormatInt(r.Seconds, 10), csvInt(r.Cost), csvInt(r.Balance), strconv.Itoa(r.Devices), r.Source})
			})
			if e != nil {
				return e
			}
		}
		return nil
	})
	if err != nil {
		historyError(w, err)
		return
	}
	if archive {
		m, err := file.Create("manifest.json")
		if err != nil || json.NewEncoder(m).Encode(historyManifest{1, x.User, count, historyUnits, hex.EncodeToString(hash.Sum(nil))}) != nil || file.Close() != nil || out.Len() > maxHistoryZip {
			historyError(w, errParams)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="ipgw-history.zip"`)
	} else {
		sheet.Flush()
		if sheet.Error() != nil {
			historyError(w, sheet.Error())
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="ipgw-history.csv"`)
	}
	_, _ = w.Write(out.Bytes())
}

type importReport struct {
	Added      int    `json:"added"`
	Duplicates int    `json:"duplicates"`
	Conflicts  int    `json:"conflicts"`
	Expired    int    `json:"expired"`
	Disabled   int    `json:"disabled"`
	Digest     string `json:"digest"`
}

func strictHistoryJSON(data []byte, v any) bool {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	return json.Valid(data) && d.Decode(v) == nil
}
func (s *Server) importHistory(w http.ResponseWriter, r *http.Request, win string) {
	params := r.URL.Query()
	list, err := s.historyAccounts(win)
	if err != nil {
		historyError(w, err)
		return
	}
	x, ok := list[params.Get("account")]
	if !ok || x.Policy.Revision != params.Get("revision") || x.Policy.Archived || len(x.Policy.Months) == 0 {
		historyError(w, errParams)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxHistoryZip))
	if err != nil {
		historyError(w, errParams)
		return
	}
	report, err := s.readArchive(r, x, data, params.Get("apply"))
	if err != nil {
		historyError(w, err)
		return
	}
	if params.Get("apply") != "" && report.Added > 0 {
		s.broker.Publish("history_changed", map[string]bool{"import": true})
	}
	writeOKJSON(w, 200, report)
}
func (s *Server) readArchive(req *http.Request, x historyAccount, data []byte, apply string) (importReport, error) {
	report := importReport{}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(z.File) != 2 {
		return report, errParams
	}
	entries := map[string]*zip.File{}
	for _, f := range z.File {
		entries[f.Name] = f
	}
	meta, items := entries["manifest.json"], entries["records.ndjson"]
	if meta == nil || items == nil || meta.UncompressedSize64 > 4096 || items.UncompressedSize64 > maxHistoryData {
		return report, errParams
	}
	f, err := meta.Open()
	if err != nil {
		return report, errParams
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 4097))
	var m historyManifest
	if err != nil || len(raw) > 4096 || !strictHistoryJSON(raw, &m) || m.Version != 1 || m.Units != historyUnits || m.User != x.User {
		return report, errParams
	}
	report.Digest = fmt.Sprintf("%x", sha256.Sum256(data))
	if apply != "" && report.Digest != apply {
		return report, errParams
	}
	body, err := items.Open()
	if err != nil {
		return report, errParams
	}
	defer body.Close()
	h := sha256.New()
	input := bufio.NewScanner(io.TeeReader(io.LimitReader(body, maxHistoryData+1), h))
	count := 0
	err = s.historyTransaction(req.Context(), historyMode{write: apply != "", once: true}, func(tx *sql.Tx) error {
		p, e := getPolicy(tx, x.ID)
		if e != nil {
			return e
		}
		if x.generation != s.archive.generation.Load() || p.Revision != x.Policy.Revision {
			return errHistoryChanged
		}
		if _, e = tx.Exec("CREATE TEMP TABLE incoming (k TEXT,id TEXT,PRIMARY KEY(k,id)) WITHOUT ROWID"); e != nil {
			return e
		}
		for input.Scan() {
			if e = req.Context().Err(); e != nil {
				return e
			}
			var r historyRow
			if !strictHistoryJSON(input.Bytes(), &r) || !r.validate() || !validTransferFields(r) {
				return errParams
			}
			normalizeSnapshotUnit(&r)
			if _, e = tx.Exec("INSERT INTO incoming VALUES(?,?)", r.Kind, r.Key); e != nil {
				return errParams
			}
			count++
			if _, enabled := p.Months[r.Kind]; !enabled {
				report.Disabled++
				continue
			}
			if !stored(p, r, true) {
				report.Expired++
				continue
			}
			var prev string
			e = tx.QueryRow("SELECT data FROM vault.records WHERE a=? AND k=? AND id=?", x.ID, r.Kind, r.Key).Scan(&prev)
			if e == nil {
				var old historyRow
				if json.Unmarshal([]byte(prev), &old) != nil {
					return errInvalidHistory
				}
				if !normalizeSnapshotUnit(&old) {
					return errInvalidHistory
				}
				old.Observed = r.Observed
				old.Imported = r.Imported
				if encoded(old) == encoded(r) {
					report.Duplicates++
				} else {
					report.Conflicts++
				}
				continue
			}
			if !errors.Is(e, sql.ErrNoRows) {
				return e
			}
			report.Added++
			if apply != "" {
				r.Imported = true
				if e = insertRow(tx, x.ID, "", r, true, true); e != nil {
					return e
				}
			}
		}
		if input.Err() != nil || m.Count != count || hex.EncodeToString(h.Sum(nil)) != m.SHA {
			return errParams
		}
		_, e = tx.Exec("DROP TABLE incoming")
		return e
	})
	return report, err
}
func normalizeSnapshotUnit(r *historyRow) bool {
	if r.Kind != "snapshots" {
		return true
	}
	unit, ok := dashboard.TrafficUnit(r.Unit)
	if ok {
		r.Unit = unit
	}
	return ok
}

func validTransferFields(r historyRow) bool {
	if r.Observed > time.Now().Add(time.Hour).UnixMilli() || strings.ContainsAny(r.Number+r.At, "\r\n\t\x00") {
		return false
	}
	if r.Kind != "snapshots" && (r.Source != "" || r.Unit != "" || r.Decimals != nil || r.Devices != 0 || r.Balance != nil || r.Overdue) {
		return false
	}
	if r.Kind != "usage" && (r.IP != "" || r.Start != "" || r.Occurrence != 0) {
		return false
	}
	switch r.Kind {
	case "snapshots":
		if r.Number != "" || r.At[:19] != stamp(time.UnixMilli(r.Observed))[:19] || r.Decimals != nil && (*r.Decimals < 0 || *r.Decimals > 18) {
			return false
		}
		return normalizeSnapshotUnit(&r)
	case "daily":
		return r.Number == "" && r.Cost == nil && r.Seconds == 0
	case "usage":
		return r.Number == "" && r.Cost == nil
	case "recharges":
		return r.Cost == nil && r.Seconds == 0
	default:
		return r.At != ""
	}
}
