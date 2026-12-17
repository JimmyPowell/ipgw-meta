package webui

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
)

type historyRow struct {
	Kind       string `json:"kind"`
	Key        string `json:"key"`
	Date       string `json:"date"`
	At         string `json:"at"`
	Value      int64  `json:"value"`
	Number     string `json:"number,omitempty"`
	IP         string `json:"ip,omitempty"`
	Start      string `json:"start,omitempty"`
	Seconds    int64  `json:"seconds,omitempty"`
	Cost       *int64 `json:"cost,omitempty"`
	Balance    *int64 `json:"balance,omitempty"`
	Devices    int    `json:"devices,omitempty"`
	Overdue    bool   `json:"overdue,omitempty"`
	Source     string `json:"source,omitempty"`
	Unit       string `json:"unit,omitempty"`
	Decimals   *int   `json:"decimals,omitempty"`
	Occurrence int    `json:"occurrence,omitempty"`
	Observed   int64  `json:"observed"`
	Imported   bool   `json:"imported,omitempty"`
}

func localDay(t time.Time) string { return t.In(campusTime).Format("2006-01-02") }
func stamp(t time.Time) string    { return t.In(campusTime).Format("2006-01-02 15:04:05.000000000") }
func money(m *ipgw.Money) *int64 {
	if m == nil || m.Currency != "CNY" {
		return nil
	}
	v := m.MinorUnits
	return &v
}
func billDate(raw string) string {
	for _, f := range []string{"2006-01", "2006-01-02", "2006-01-02 15:04", "2006-01-02 15:04:05", time.RFC3339} {
		if t, err := time.ParseInLocation(f, raw, campusTime); err == nil {
			return localDay(t)
		}
	}
	return ""
}
func (r historyRow) identity() string {
	switch r.Kind {
	case "daily":
		return digest("daily", r.Date)
	case "usage":
		return digest(r.Start, r.At, r.IP, fmt.Sprint(r.Value), fmt.Sprint(r.Seconds), strconv.Itoa(r.Occurrence))
	case "snapshots":
		return digest(r.Source, r.At)
	default:
		return digest(r.Number, r.At)
	}
}
func (r historyRow) validate() bool {
	if !validKind(r.Kind) || r.Key != r.identity() || r.Observed <= 0 || len(r.At) > 100 || len(r.Number) > 128 || r.Seconds < 0 || r.Devices < 0 {
		return false
	}
	if r.Kind == "daily" {
		t, e := time.Parse(time.DateOnly, r.Date)
		return e == nil && t.Year() > 0 && r.Date == r.At && r.Value >= 0 && r.Date <= localDay(time.UnixMilli(r.Observed))
	}
	if r.Kind == "bills" {
		return r.Value >= 0 && r.Number != "" && r.Date == billDate(r.At)
	}
	t, err := time.ParseInLocation("2006-01-02 15:04:05.000000000", r.At, campusTime)
	if err != nil || r.Date != localDay(t) {
		return false
	}
	switch r.Kind {
	case "usage":
		_, e := netip.ParseAddr(r.IP)
		_, st := time.ParseInLocation("2006-01-02 15:04:05.000000000", r.Start, campusTime)
		return e == nil && st == nil && r.Start <= r.At && r.Occurrence >= 0 && r.Value >= 0
	case "recharges":
		return r.Number != ""
	default:
		return r.Value >= 0 && (r.Source == "package" || r.Source == "gateway")
	}
}
func historyRows(v any) []historyRow {
	var out []historyRow
	add := func(r historyRow) { r.Key = r.identity(); r.Observed = time.Now().UnixMilli(); out = append(out, r) }
	switch records := v.(type) {
	case []ipgw.DailyTraffic:
		for _, x := range records {
			add(historyRow{Kind: "daily", Date: x.Date, At: x.Date, Value: x.TrafficBytes})
		}
	case []ipgw.UsageRecord:
		for _, x := range records {
			add(historyRow{Kind: "usage", Start: stamp(x.StartedAt), At: stamp(x.EndedAt), Date: localDay(x.EndedAt), Value: x.TrafficBytes, IP: x.IP.String(), Seconds: x.DurationSeconds})
		}
	case []ipgw.BillRecord:
		for _, x := range records {
			add(historyRow{Kind: "bills", At: x.Date, Date: billDate(x.Date), Value: x.TrafficBytes, Number: x.ID, Cost: money(x.Cost), Seconds: x.DurationSeconds})
		}
	case []ipgw.RechargeRecord:
		for _, x := range records {
			if m := money(x.Amount); m != nil {
				add(historyRow{Kind: "recharges", At: stamp(x.PaidAt), Date: localDay(x.PaidAt), Number: x.ID, Value: *m})
			}
		}
	}
	return out
}

type usageSequence struct {
	tail   []historyRow
	counts map[string]int
}

func (seq *usageSequence) merge(page []historyRow) []historyRow {
	if len(page) == 0 || page[0].Kind != "usage" {
		return page
	}
	if seq.counts == nil {
		seq.counts = make(map[string]int)
	}
	overlap := min(len(seq.tail), len(page))
	for ; overlap > 0; overlap-- {
		same := true
		for i, x := range seq.tail[len(seq.tail)-overlap:] {
			if x.Key != page[i].Key {
				same = false
				break
			}
		}
		if same {
			break
		}
	}
	seq.tail = append([]historyRow(nil), page...)
	for i := range page[overlap:] {
		r := &page[i+overlap]
		r.Occurrence = seq.counts[r.Key]
		seq.counts[r.Key]++
		r.Key = r.identity()
	}
	return page[overlap:]
}
func packageRow(ctx context.Context, dash app.DashboardSession, x ipgw.AccountSummary) historyRow {
	r := historyRow{Kind: "snapshots", Source: "package", Date: localDay(x.ObservedAt), At: stamp(x.ObservedAt), Value: x.Package.UsedTrafficBytes, Seconds: x.Package.UsedDurationSeconds, Cost: money(x.Package.PackageCost), Balance: money(x.Package.Balance), Devices: x.OnlineSessionCount, Overdue: x.Package.Overdue, Observed: x.ObservedAt.UnixMilli()}
	if provider, ok := dash.(interface {
		TrafficSnapshot(context.Context) (ipgw.TrafficSnapshot, error)
	}); ok {
		if raw, e := provider.TrafficSnapshot(ctx); e == nil && raw.ObservedAt.Equal(x.ObservedAt) {
			r.Unit = raw.DisplayUnit
			r.Decimals = raw.DisplayDecimals
		}
	}
	r.Key = r.identity()
	return r
}
func (r historyRow) reading(a string) ipgw.TrafficSnapshot {
	t, _ := time.ParseInLocation("2006-01-02 15:04:05.000000000", r.At, campusTime)
	return ipgw.TrafficSnapshot{Account: a, Source: r.Source, ObservedAt: t.UTC(), Bytes: r.Value, Period: ipgw.BillingMonth(t), DisplayUnit: r.Unit, DisplayDecimals: r.Decimals}
}

// Official traffic is keyed by campus day, with no intraday precision.
// After a clear only the next day can be restored by an incremental query.
func (p policy) incrementalSince(kind string) string {
	since := p.Since[kind]
	if kind == "daily" {
		since, _, _ = strings.Cut(since, " ")
	}
	return since
}
func stored(p policy, r historyRow, full bool) bool {
	n, ok := p.Months[r.Kind]
	if !ok {
		return false
	}
	date := r.Date
	if date == "" {
		date = localDay(time.UnixMilli(r.Observed))
	}
	since := p.incrementalSince(r.Kind)
	return date >= cutoff(n, time.Now()) && (full || since == "" || r.Date != "" && r.At > since)
}

func insertRow(tx *sql.Tx, a, win string, r historyRow, keep bool, ignore bool) error {
	args := []any{a, r.Kind, r.Key, r.Date, r.At, r.Value, r.Number, r.IP, r.Source, encoded(r)}
	sqlText := "INSERT OR REPLACE INTO vault.records VALUES(?,?,?,?,?,?,?,?,?,?)"
	if ignore {
		sqlText = "INSERT OR IGNORE INTO vault.records VALUES(?,?,?,?,?,?,?,?,?,?)"
	}
	if !keep {
		if win == "" {
			return nil
		}
		sqlText = "INSERT OR REPLACE INTO staged VALUES(?,?,?,?,?,?,?,?,?,?,?,?,0)"
		args = append(args, win, time.Now().Add(24*time.Hour).Unix())
	}
	_, err := tx.Exec(sqlText, args...)
	return err
}
func (s *Server) saveRows(a, rev, win string, rows []historyRow, full bool) error {
	return s.writeHistory(context.Background(), a, rev, win, rows, full, nil, "", s.archive.generation.Load())
}

// Guard writes in the same transaction as their authorization check. A
// cancellation or replaced lease may leave the record generation unchanged.
func checkWriter(tx *sql.Tx, a string, p policy, job string) error {
	if job == "" || len(p.Months) == 0 {
		return nil
	}
	var owned bool
	if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM vault.jobs WHERE a=? AND owner=? AND until_ms>?)", a, job, time.Now().UnixMilli()).Scan(&owned); err != nil {
		return err
	}
	if !owned {
		return context.Canceled
	}
	return nil
}

// Rows and coverage must use exactly the same generation and lease check.
func historyWriter(tx *sql.Tx, a, rev, job string, windowOnly bool) (policy, error) {
	p, err := getPolicy(tx, a)
	if err != nil {
		return policy{}, err
	}
	if !p.accepts(rev) && windowOnly && !p.Archived && len(p.Months) > 0 {
		// A grant from another window cannot adopt this private job.
		p.Months = nil
	} else if !p.accepts(rev) || p.Archived {
		return policy{}, errHistoryChanged
	}
	return p, checkWriter(tx, a, p, job)
}

func (s *Server) writeHistory(ctx context.Context, a, rev, win string, rows []historyRow, full bool, manual *bool, job string, generation uint64) error {
	if len(rows) == 0 {
		return nil
	}
	notify := false
	windowOnly := s.windowHistoryTask(a, job)
	err := s.historyWrite(ctx, false, func(tx *sql.Tx) error {
		// A request begun in temporary mode can finish after recovery,
		// even for an account with no persistent policy yet.
		if generation != s.archive.generation.Load() {
			return errHistoryChanged
		}
		notify = false
		p, err := historyWriter(tx, a, rev, job, windowOnly)
		if err != nil {
			return err
		}
		if win != "" {
			var closed int
			if err = tx.QueryRow("SELECT count(*) FROM closed_windows WHERE win=?", win).Scan(&closed); err != nil {
				return err
			}
			if closed != 0 {
				win = ""
			}
		}
		for _, r := range rows {
			keep := stored(p, r, full)
			if _, enabled := p.Months[r.Kind]; enabled && !keep {
				if manual != nil {
					return errHistoryChanged
				}
				continue
			}
			if manual != nil {
				if !keep && win == "" {
					return errHistoryChanged
				}
				*manual = keep
			}
			if manual == nil && r.Source == "gateway" {
				var prior string
				if err = tx.QueryRow("SELECT coalesce(max(stamp),'') FROM vault.records WHERE a=? AND k='snapshots' AND src='gateway'", a).Scan(&prior); err != nil {
					return err
				}
				if prior > stamp(time.UnixMilli(r.Observed).Add(-15*time.Minute)) {
					continue
				}
			}
			if err = insertRow(tx, a, win, r, keep, false); err != nil {
				return err
			}
			if keep && r.Kind == "snapshots" {
				notify = true
			}
			if keep && win != "" {
				if _, err = tx.Exec("DELETE FROM staged WHERE win=? AND a=? AND k=? AND id=?", win, a, r.Kind, r.Key); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err == nil && notify {
		s.broker.Publish("history_changed", map[string]bool{"snapshots": true})
	}
	return err
}

type historyFilter struct {
	Kind   string `json:"kind"`
	From   string `json:"from"`
	To     string `json:"to"`
	Search string `json:"search"`
	Source string `json:"source"`
	Sort   string `json:"sort"`
	Asc    bool   `json:"asc"`
	Page   int    `json:"page"`
	Size   int    `json:"size"`
}

func queryRows(a, win string, f historyFilter) (string, []any) {
	query := " FROM (SELECT d,stamp,num,ip,value,id,src,data FROM vault.records WHERE a=? AND k=? UNION ALL SELECT d,stamp,num,ip,value,id,src,data FROM staged t WHERE win=? AND a=? AND k=? AND NOT EXISTS(SELECT 1 FROM vault.records r WHERE r.a=t.a AND r.k=t.k AND r.id=t.id)) WHERE 1=1"
	// Official daily totals may be corrected. Resolve the overlap before
	// applying filters, so charts, details and both export formats agree.
	if f.Kind == "daily" {
		query = ` FROM (
            SELECT *, row_number() OVER (PARTITION BY id ORDER BY json_extract(data,'$.observed') DESC, persisted DESC) AS priority
            FROM (
                SELECT d,stamp,num,ip,value,id,src,data,1 AS persisted FROM vault.records WHERE a=? AND k=?
                UNION ALL
                SELECT d,stamp,num,ip,value,id,src,data,0 FROM staged WHERE win=? AND a=? AND k=?
            )
        ) WHERE priority=1`
	}
	args := []any{a, f.Kind, win, a, f.Kind}
	for _, x := range []struct{ stmt, field string }{{"d>=?", f.From}, {"d<=?", f.To}, {"src=?", f.Source}, {"instr(ip||num,?)>0", f.Search}} {
		if x.field != "" {
			query += " AND " + x.stmt
			args = append(args, x.field)
		}
	}
	return query, args
}
func scanRecordRows(rows *sql.Rows, visit func(historyRow) error) error {
	defer rows.Close()
	for rows.Next() {
		var raw string
		var r historyRow
		if err := rows.Scan(&raw); err != nil {
			return err
		}
		if json.Unmarshal([]byte(raw), &r) != nil {
			return errInvalidHistory
		}
		if err := visit(r); err != nil {
			return err
		}
	}
	return rows.Err()
}
func listRecords(tx *sql.Tx, a, win string, f historyFilter) (any, error) {
	if f.Page < 1 || f.Page > 10000000 {
		f.Page = 1
	}
	if f.Size != 20 && f.Size != 50 && f.Size != 100 {
		f.Size = 10
	}
	q, args := queryRows(a, win, f)
	var total int
	if err := tx.QueryRow("SELECT count(*)"+q, args...).Scan(&total); err != nil {
		return nil, err
	}
	field := "stamp"
	if f.Sort == "value" {
		field = "value"
	} else if f.Sort == "cost" {
		field = "json_extract(data,'$.cost')"
	}
	if !f.Asc {
		field += " DESC"
	}
	rs, err := tx.Query("SELECT data"+q+" ORDER BY "+field+",id LIMIT ? OFFSET ?", append(args, f.Size, (f.Page-1)*f.Size)...)
	if err != nil {
		return nil, err
	}
	out := []historyRow{}
	err = scanRecordRows(rs, func(r historyRow) error { out = append(out, r); return nil })
	if err != nil {
		return nil, err
	}
	result := map[string]any{"records": out, "total": total}
	coverage, err := readCoverage(tx, a, win, f)
	if coverage != nil {
		result["coverage"] = coverage
	}
	return result, err
}

type chartPoint struct {
	Date    string `json:"date"`
	Key     string `json:"key"`
	Value   int64  `json:"value"`
	Count   int    `json:"count"`
	Source  string `json:"source,omitempty"`
	Partial bool   `json:"partial,omitempty"`
	Break   bool   `json:"break,omitempty"`
}

// Each account has at most one authoritative reading per calendar day.
// Keep zeroes and fill only missing dates from a lower-priority source.
func dailyPoints(tx *sql.Tx, a, win string, f historyFilter) ([]chartPoint, error) {
	f.Kind, f.Source, f.Search = "daily", "", ""
	q, args := queryRows(a, win, f)
	rs, err := tx.Query("SELECT d,value"+q+" ORDER BY d", args...)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	points := []chartPoint{}
	for rs.Next() {
		p := chartPoint{Count: 1, Source: "official"}
		if err := rs.Scan(&p.Date, &p.Value); err != nil {
			return nil, err
		}
		p.Key = p.Date
		points = append(points, p)
	}
	return points, rs.Err()
}

func selectTraffic(points []chartPoint, source string) []chartPoint {
	out := []chartPoint{}
	seen := make(map[string]bool)
	for _, p := range points {
		estimate := p.Source == "package" || p.Source == "gateway"
		if source != "" && source != "combined" && source != p.Source && !(source == "estimates" && estimate) {
			continue
		}
		if !seen[p.Date] {
			out = append(out, p)
			seen[p.Date] = true
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out
}

func statistics(tx *sql.Tx, a, win string, f historyFilter) (any, error) {
	requested := f.Source
	if f.Kind != "snapshots" {
		f.Source = ""
	}
	q, args := queryRows(a, win, f)
	points := []chartPoint{}
	alternatives := []chartPoint{}
	skipped := 0
	if f.Kind == "daily" {
		var err error
		points, err = dailyPoints(tx, a, win, f)
		if err != nil {
			return nil, err
		}
	} else if f.Kind == "usage" || f.Kind == "recharges" {
		group := "d"
		if f.Kind == "recharges" {
			group = "substr(d,1,7)"
		}
		rs, err := tx.Query("SELECT "+group+",sum(value),count(*)"+q+" GROUP BY "+group+" ORDER BY 1", args...)
		if err != nil {
			return nil, err
		}
		for rs.Next() {
			var p chartPoint
			if err = rs.Scan(&p.Date, &p.Value, &p.Count); err != nil {
				rs.Close()
				return nil, err
			}
			p.Key = p.Date
			p.Source = f.Kind
			points = append(points, p)
		}
		if err = rs.Close(); err != nil {
			return nil, err
		}
		if f.Kind == "usage" {
			alternatives, err = dailyPoints(tx, a, win, f)
			if err != nil {
				return nil, err
			}
			alternatives = append(alternatives, points...)
			for _, source := range []string{"package", "gateway"} {
				f.Kind = "snapshots"
				f.Source = source
				deltas, err := snapshotPoints(tx, a, win, f, true)
				if err != nil {
					return nil, err
				}
				alternatives = append(alternatives, deltas...)
			}
			f.Kind = "usage"
			points = selectTraffic(alternatives, requested)
		}
	} else if f.Kind == "bills" {
		rs, err := tx.Query("SELECT data"+q+" ORDER BY d,stamp,id", args...)
		if err != nil {
			return nil, err
		}
		var bills []historyRow
		err = scanRecordRows(rs, func(r historyRow) error {
			if r.Date == "" {
				skipped++
				return nil
			}
			bills = append(bills, r)
			points = append(points, chartPoint{Date: r.At, Key: r.Key, Value: r.Value, Count: 1})
			return nil
		})
		if err != nil {
			return nil, err
		}
		old, unresolved, err := legacyPoints(tx, a, bills)
		if err != nil {
			return nil, err
		}
		for _, p := range old {
			d := billDate(p.Date)
			if d >= f.From && (f.To == "" || d <= f.To) {
				points = append(points, p)
			}
		}
		skipped += unresolved
	} else {
		var err error
		points, err = snapshotPoints(tx, a, win, f, false)
		if err != nil {
			return nil, err
		}
	}
	coverage, err := readCoverage(tx, a, win, f)
	if err != nil {
		return nil, err
	}
	return map[string]any{"points": points, "sources": alternatives, "skipped": skipped, "coverage": coverage}, nil
}

func snapshotPoints(tx *sql.Tx, a, win string, f historyFilter, estimate bool) ([]chartPoint, error) {
	q, args := queryRows(a, win, f)
	rs, err := tx.Query("SELECT data"+q+" ORDER BY stamp", args...)
	if err != nil {
		return nil, err
	}
	points := []chartPoint{}
	var prev ipgw.TrafficSnapshot
	err = scanRecordRows(rs, func(r historyRow) error {
		curr := r.reading(a)
		delta, e := ipgw.CompareTrafficSnapshots(prev, curr)
		if estimate {
			if e == nil && localDay(prev.ObservedAt) == r.Date {
				i := len(points) - 1
				if i < 0 || points[i].Date != r.Date {
					points = append(points, chartPoint{Date: r.Date, Key: r.Date, Partial: true, Source: r.Source})
					i++
				}
				points[i].Value += delta.Increase
				points[i].Count++
			}
		} else {
			points = append(points, chartPoint{Date: r.At, Key: r.Key, Value: r.Value, Source: r.Source, Count: 1, Break: e != nil})
		}
		prev = curr
		return nil
	})
	return points, err
}
func legacyPoints(tx *sql.Tx, a string, bills []historyRow) ([]chartPoint, int, error) {
	rows, err := tx.Query("SELECT body FROM vault.reduced WHERE json_extract(body,'$.account')=?", a)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var list []billHistory
	for rows.Next() {
		var h billHistory
		var body string
		if rows.Scan(&body) != nil || json.Unmarshal([]byte(body), &h) != nil {
			return nil, 0, errInvalidHistory
		}
		h.merge(nil, time.Now())
		if h.Enabled {
			list = append(list, h)
		}
	}
	var out []chartPoint
	pending := 0
	for _, h := range list {
		resolved := map[string]bool{}
		for _, r := range bills {
			resolved[digest(h.Original, r.Number, r.At)] = true
		}
		for _, p := range h.Points {
			if resolved[p.Key] {
				continue
			}
			if len(list) > 1 {
				pending++
				continue
			}
			out = append(out, chartPoint{Key: p.Key, Date: p.Date, Value: p.Bytes, Count: 1})
		}
	}
	return out, pending, rows.Err()
}

func readCoverage(tx *sql.Tx, a, win string, f historyFilter) (*coverageInfo, error) {
	var info string
	err := tx.QueryRow("SELECT body FROM vault.coverage WHERE a=? AND k=? UNION ALL SELECT body FROM window_coverage WHERE win=? AND a=? AND k=? LIMIT 1", a, f.Kind, win, a, f.Kind).Scan(&info)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	var coverage *coverageInfo
	if info != "" {
		var item coverageInfo
		if json.Unmarshal([]byte(info), &item) != nil {
			return nil, errInvalidHistory
		}
		p, e := getPolicy(tx, a)
		if e != nil {
			return nil, e
		}
		if item.clip(cutoff(p.Months[f.Kind], time.Now())) {
			coverage = &item
		}
	}
	return coverage, nil
}
