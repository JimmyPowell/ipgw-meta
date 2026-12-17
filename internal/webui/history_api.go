package webui

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

const historyPrefix = "/api/v1/account/history/"

type historyRequest struct {
	BackfillOnce bool           `json:"backfill_once,omitempty"`
	Source       string         `json:"source"`
	Account      string         `json:"account"`
	Revision     string         `json:"revision"`
	Action       string         `json:"action"`
	Filter       historyFilter  `json:"filter"`
	Months       map[string]int `json:"months"`
	Auto         bool           `json:"auto"`
	Hours        int            `json:"hours"`
	Profile      string         `json:"profile"`
	Binding      string         `json:"binding,omitempty"`
	Consent      bool           `json:"consent"`
	Password     string         `json:"password"`
	Full         bool           `json:"full"`
	First        string         `json:"first"`
	Second       string         `json:"second"`
}
type historyAccount struct {
	generation uint64
	ID         string      `json:"id"`
	User       string      `json:"user"`
	Profiles   []string    `json:"profiles"`
	Policy     policy      `json:"policy"`
	Count      int         `json:"count"`
	Reduced    int         `json:"reduced"`
	Recent     *historyRow `json:"recent,omitempty"`
}

var errParams = errors.New("invalid history action")

// Match stored(): use the observation day only for retention. An unknown
// settlement date is never evidence that a record postdates a clear.
const retentionDaySQL = `coalesce(nullif(d,''),date(json_extract(data,'$.observed')/1000,'unixepoch','+8 hours'))`
const promotableSQL = ` FROM staged WHERE win=? AND a=? AND k=? AND recovered=0 AND ` + retentionDaySQL + `>=?
    AND (?='' OR (d<>'' AND stamp>?))
    AND NOT EXISTS(SELECT 1 FROM vault.records v WHERE v.a=staged.a AND v.k=staged.k AND v.id=staged.id)`

func windowID(r *http.Request) string {
	id := r.Header.Get("X-History-Window")
	if len(id) < 16 || len(id) > 100 {
		return ""
	}
	return digest("window", id)
}
func (s *Server) historyAccounts(win string) (map[string]historyAccount, error) {
	return s.historyAccountsContext(context.Background(), win)
}
func (s *Server) historyAccountsContext(ctx context.Context, win string) (map[string]historyAccount, error) {
	cfg, _, err := s.opts.Store.Load()
	if err != nil {
		return nil, err
	}
	accounts := map[string]historyAccount{}
	for name, p := range cfg.Profiles {
		a := accountKey(p.Username)
		x := accounts[a]
		x.User = p.Username
		x.ID = a
		x.Profiles = append(x.Profiles, name)
		sort.Strings(x.Profiles)
		accounts[a] = x
	}
	err = s.historyRead(ctx, func(tx *sql.Tx) error {
		rows, e := tx.Query("SELECT a,json_extract(body,'$.user') FROM vault.accounts WHERE json_extract(body,'$.user') IS NOT NULL")
		if e != nil {
			return e
		}
		for rows.Next() {
			var a, u string
			if e = rows.Scan(&a, &u); e != nil {
				rows.Close()
				return e
			}
			x := accounts[a]
			x.ID = a
			x.User = u
			accounts[a] = x
		}
		if e = rows.Close(); e != nil {
			return e
		}
		for a, x := range accounts {
			x.generation = s.archive.generation.Load()
			if x.Policy, e = getPolicy(tx, a); e != nil {
				return e
			}
			if historyDue(x.Policy, time.Now()) {
				if e = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM vault.jobs WHERE a=? AND until_ms>? AND json_extract(body,'$.automatic')=0)", a, time.Now().UnixMilli()).Scan(&x.Policy.WaitingManual); e != nil {
					return e
				}
			}
			if e = tx.QueryRow("SELECT count(*) FROM vault.records WHERE a=?", a).Scan(&x.Count); e != nil {
				return e
			}
			if e = tx.QueryRow("SELECT coalesce(sum(json_array_length(body,'$.points')),0) FROM vault.reduced WHERE json_extract(body,'$.account')=?", a).Scan(&x.Reduced); e != nil {
				return e
			}
			var raw string
			if e = tx.QueryRow(`SELECT data FROM (SELECT data,stamp FROM vault.records WHERE a=? AND k='snapshots' AND src='package' UNION ALL SELECT data,stamp FROM staged WHERE a=? AND win=? AND k='snapshots' AND src='package') ORDER BY stamp DESC LIMIT 1`, a, a, win).Scan(&raw); e == nil {
				if json.Unmarshal([]byte(raw), &x.Recent) != nil {
					return errInvalidHistory
				}
			} else if !errors.Is(e, sql.ErrNoRows) {
				return e
			}
			accounts[a] = x
		}
		return nil
	})
	if err == nil {
		for id, x := range accounts {
			if x.Policy.WaitingManual || !historyDue(x.Policy, time.Now()) {
				continue
			}
			if release, e := s.enterHistory(id); e == nil {
				release()
			} else if errors.Is(e, errInProgress) {
				x.Policy.WaitingManual = true
				accounts[id] = x
			}
		}
	}
	return accounts, err
}
func sourceBinding(name string, p config.Profile) string {
	return digest(name, p.Username, p.Network.BindIP, string(p.Credential.Provider), p.Credential.Reference)
}
func (s *Server) changeHistory(op, win string, x historyAccount, r historyRequest) error {
	return s.changeHistoryContext(context.Background(), op, win, x, r)
}
func (s *Server) changeHistoryContext(ctx context.Context, op, win string, x historyAccount, r historyRequest) error {
	a := x.ID
	if r.Revision == "" || r.BackfillOnce && op != "settings" {
		return errParams
	}
	// Keep admission and completion ordered with policy edits. In particular,
	// the first storage grant may turn a window-local manual task into a
	// durable task without losing its remaining pages.
	h := &s.history
	h.mu.Lock()
	defer h.mu.Unlock()
	task, local := h.jobs[a]
	revision := rand.Text()
	scheduleOnly := op == "settings" && r.Action == "schedule"
	promote, private := false, false
	err := s.historyWrite(ctx, true, func(tx *sql.Tx) error {
		promote, private = false, false
		p, err := getPolicy(tx, a)
		if err != nil {
			return err
		}
		if x.generation != s.archive.generation.Load() || p.Revision != r.Revision {
			return errHistoryChanged
		}
		now := time.Now()
		switch op {
		case "settings":
			if r.Action != "" && r.Action != "storage" && r.Action != "schedule" {
				return errParams
			}
			if r.Action == "schedule" {
				r.Months = p.Months
			}
			if r.Action == "storage" {
				r.Hours = p.Hours
			}
			if r.Months == nil || r.Hours < 1 || r.Hours > 168 || p.Archived {
				return errParams
			}
			for k, n := range r.Months {
				if !validKind(k) || !(validRetention(n) || n == 36 || n == 48 || n == 0) {
					return errParams
				}
			}
			if r.BackfillOnce {
				_, usage := r.Months["usage"]
				_, bills := r.Months["bills"]
				_, recharges := r.Months["recharges"]
				if !r.Auto || !r.Consent || r.Action == "storage" || p.Auto || r.Full || !usage && !bills && !recharges {
					return errParams
				}
				p.Backfill = "waiting"
			} else if p.Backfill == "waiting" {
				p.Backfill = "incomplete"
			}
			if err := s.checkHistoryScope(p, r); err != nil {
				return err
			}
			if r.Action == "storage" && len(r.Months) > 0 {
				// A retention edit never grants access to a changed credential
				// or clears an existing pause.
				if p.Auto {
					for k := range r.Months {
						if _, old := p.Months[k]; !old {
							if !r.Consent {
								return errParams
							}
							if k == "daily" {
								p.OfficialAt = 0
							}
							if k == "bills" || k == "recharges" {
								p.Daily = 0
							}
							if p.Pause == "" {
								p.Next = now.Unix()
							}
						}
					}
				}
			} else {
				if r.Action == "storage" {
					r.Auto = false
				}
				if r.Auto {
					if err := s.authorizeHistory(x, &p, r, now); err != nil {
						return err
					}
				} else {
					p.disableSync()
				}
				p.Hours = r.Hours
			}
			if r.Action == "schedule" {
				if _, err = tx.Exec("DELETE FROM vault.jobs WHERE a=? AND json_extract(body,'$.automatic')=1", a); err != nil {
					return err
				}
				p.DataRevision = p.recordsRevision()
				p.Revision = revision
				return savePolicy(tx, a, p)
			}
			// First opt-in applies to the confirming window only, regardless
			// of whether scheduling is also enabled. Other windows keep their
			// private generation and never acquire the new persistent lease.
			if len(p.Months) == 0 && len(r.Months) > 0 && local && task.window != "" && !task.progress.Automatic && task.progress.State == "running" {
				promote = win == task.window
				private = !promote
			}
			for _, k := range kinds {
				_, was := p.Months[k]
				n, enabled := r.Months[k]
				if !enabled && was {
					if _, err = tx.Exec("DELETE FROM window_coverage WHERE a=? AND k=?", a, k); err != nil {
						return err
					}
					if k == "bills" {
						if _, err = tx.Exec("DELETE FROM vault.reduced WHERE json_extract(body,'$.account')=?", a); err != nil {
							return err
						}
					}
					p.Since[k] = stamp(now)
					if _, err = tx.Exec("DELETE FROM staged WHERE a=? AND k=?", a, k); err != nil {
						return err
					}
					if _, err = tx.Exec("DELETE FROM vault.coverage WHERE a=? AND k=?", a, k); err != nil {
						return err
					}
				}
				if enabled && !was && win != "" {
					if _, err = tx.Exec(`INSERT OR IGNORE INTO vault.records SELECT a,k,id,d,stamp,value,num,ip,src,data `+promotableSQL, win, a, k, cutoff(n, now), p.incrementalSince(k), p.incrementalSince(k)); err != nil {
						return err
					}
				}
				if enabled {
					if _, err = tx.Exec("DELETE FROM staged WHERE win=? AND a=? AND k=? AND recovered=0 AND ("+retentionDaySQL+"<? OR EXISTS(SELECT 1 FROM vault.records v WHERE v.a=staged.a AND v.k=staged.k AND v.id=staged.id))", win, a, k, cutoff(n, now)); err != nil {
						return err
					}
					if !was && win != "" {
						if _, err = tx.Exec("INSERT OR REPLACE INTO vault.coverage SELECT a,k,body FROM window_coverage WHERE win=? AND a=? AND k=?", win, a, k); err != nil {
							return err
						}
						if _, err = tx.Exec("DELETE FROM window_coverage WHERE win=? AND a=? AND k=?", win, a, k); err != nil {
							return err
						}
					}
				}
			}
			p.Months = r.Months
			if len(p.Months) > 0 {
				p.User = x.User
			} else {
				p.User = ""
			}
			if err = pruneRecords(tx, a, p, now); err != nil {
				return err
			}
		case "clear", "delete":
			if op == "delete" && !p.Archived {
				return errParams
			}
			if op == "delete" && r.Filter.Kind != "" {
				return errParams
			}
			if r.Filter.Kind != "" && !validKind(r.Filter.Kind) {
				return errParams
			}
			for _, k := range kinds {
				if r.Filter.Kind != "" && k != r.Filter.Kind {
					continue
				}
				for _, table := range []string{"vault.records", "staged", "vault.coverage", "window_coverage"} {
					if _, err = tx.Exec("DELETE FROM "+table+" WHERE a=? AND k=?", a, k); err != nil {
						return err
					}
				}
				p.Since[k] = stamp(now)
				if k == "bills" {
					if _, err = tx.Exec("DELETE FROM vault.reduced WHERE json_extract(body,'$.account')=?", a); err != nil {
						return err
					}
				}
			}
			if op == "delete" {
				p = policy{Hours: 6, Months: map[string]int{}, Since: map[string]string{}}
			}
		case "link":
			if len(x.Profiles) == 0 || !p.Archived {
				return errParams
			}
			p.Archived = false
			p.disableSync()
		default:
			return errParams
		}
		if promote {
			if err = claimHistory(tx, task.progress); err != nil {
				return err
			}
			p.DataRevision = p.recordsRevision()
		} else {
			if _, err = tx.Exec("DELETE FROM vault.jobs WHERE a=?", a); err != nil {
				return err
			}
			p.DataRevision = ""
		}
		p.Revision = revision
		return savePolicy(tx, a, p)
	})
	if err == nil {
		delete(h.backfills, a)
		if r.BackfillOnce {
			if h.backfills == nil {
				h.backfills = make(map[string]string)
			}
			h.backfills[a] = revision
		}
	}
	if err == nil && local && !private {
		if promote {
			task.window = ""
			h.jobs[a] = task
		} else if !scheduleOnly || task.progress.Automatic {
			task.cancel()
			delete(h.jobs, a)
		}
	}
	return err
}

func historyError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errHistoryBusy):
		writeErrorJSON(w, 503, "storage_busy", "历史存储繁忙，请稍后重试", true)
	case historyWarning(err) != "":
		writeErrorJSON(w, 503, "state_error", historyWarning(err), true)
	case errors.Is(err, errDesktopHistory):
		writeErrorJSON(w, 409, "config", "此同步授权由 Windows 桌面端管理，请在该客户端调整", false)
	case errors.Is(err, errHistoryLockUnavailable):
		writeErrorJSON(w, 503, "state_error", "无法取得账号同步锁，请检查本机目录权限和文件锁支持", false)
	case errors.Is(err, errInProgress):
		writeErrorJSON(w, 409, "config", "该账号正在同步，请等待任务完成", false)
	case errors.Is(err, errOfflineReading):
		writeErrorJSON(w, 409, "config", "所选出口未在线，未记录用量", false)
	case errors.Is(err, errNoGatewayReading):
		writeErrorJSON(w, 409, "config", "账号已在线，但网关未提供流量读数。可切换到「套餐」记录用量。", false)
	case errors.Is(err, errNoReading):
		writeErrorJSON(w, 409, "config", "自助服务未提供有效的套餐用量，未记录", false)
	case errors.Is(err, errOtherAccount):
		writeErrorJSON(w, 409, "session_conflict", "在线账号与所选账号不同，未记录", false)
	case errors.Is(err, errCaptureFailed):
		writeErrorJSON(w, 502, "network", "无法获取当前读数，请检查网络及所选配置", true)
	case errors.Is(err, errParams):
		writeErrorJSON(w, 400, "invalid_argument", "请检查账号、数据类型、保存设置或同步来源", false)
	case errors.Is(err, errHistoryChanged):
		writeErrorJSON(w, 409, "config", "历史或账号已变化，请刷新后重试", false)
	default:
		writeErrorJSON(w, 503, "state_error", "本地历史暂不可用，请检查存储空间、权限和数据库版本", false)
	}
}
func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	op := strings.TrimPrefix(r.URL.Path, historyPrefix)
	win := windowID(r)
	if op == "release" && r.Method == "POST" {
		if err := s.releaseWindow(win); err != nil {
			historyError(w, err)
			return
		}
		writeOKJSON(w, 200, true)
		return
	}
	if win == "" {
		historyError(w, errParams)
		return
	}
	if op == "retry-storage" && r.Method == "POST" {
		var req struct{}
		if decodeJSONBody(r, &req) != nil {
			historyError(w, errParams)
			return
		}
		if err := s.retryHistoryStorage(r.Context()); err != nil {
			historyError(w, err)
			return
		}
		s.broker.Publish("history_changed", map[string]bool{"storage": true})
		writeOKJSON(w, 200, true)
		return
	}
	if op == "accounts" && r.Method == "GET" {
		if !s.archive.temporary.Load() {
			if _, err := s.reconcileSourcesContext(r.Context(), "", "", false); err != nil && !s.archive.temporary.Load() {
				historyError(w, err)
				return
			}
		}
		list, err := s.historyAccountsContext(r.Context(), win)
		if err != nil && historyWarning(err) != "" && s.archive.temporary.Load() {
			list, err = s.historyAccountsContext(r.Context(), win)
		}
		if err != nil {
			historyError(w, err)
			return
		}
		storage, warning := "ready", ""
		if s.archive.cleanup.Load() {
			warning = "历史迁移已完成，旧趋势文件清理失败，请检查权限"
		}
		if msg := s.archive.warning.Load(); msg != nil {
			warning = *msg
		}
		if s.archive.temporary.Load() {
			storage = "temporary"
			if warning != "" {
				warning += "。"
			}
			warning += "当前仅支持临时查询和导出，修复后请重试存储。"
		}
		var size int64
		if st, e := os.Stat(s.historyPath()); e == nil {
			size = st.Size()
		}
		writeOKJSON(w, 200, map[string]any{"accounts": list, "bytes": size, "warning": warning, "storage": storage})
		return
	}
	if op == "sync" && r.Method == "GET" {
		jobs, err := s.historyJobsContext(r.Context(), win)
		if err != nil {
			historyError(w, err)
			return
		}
		writeOKJSON(w, 200, jobs)
		return
	}
	if r.Method != "POST" {
		historyError(w, errParams)
		return
	}
	if op == "import" {
		s.importHistory(w, r, win)
		return
	}
	var req historyRequest
	if decodeJSONBody(r, &req) != nil || req.Account == "" || req.BackfillOnce && op != "settings" {
		historyError(w, errParams)
		return
	}
	if (op == "sync" || op == "capture") && req.Password != "" && !s.isSecureTransport(r) {
		writeErrorJSON(w, http.StatusForbidden, "insecure_transport", "请通过本机回环地址或 HTTPS 提交密码", false)
		return
	}
	switch op {
	case "preview", "records", "statistics", "snapshots":
		data, err := s.readAccountHistory(r.Context(), op, win, req)
		if err != nil {
			historyError(w, err)
			return
		}
		writeOKJSON(w, 200, data)
		return
	}
	accounts, err := s.historyAccountsContext(r.Context(), win)
	if err != nil {
		historyError(w, err)
		return
	}
	x, ok := accounts[req.Account]
	if !ok {
		historyError(w, errHistoryChanged)
		return
	}
	var data any = true
	switch op {
	case "capture":
		data, err = s.captureHistory(r, x, req, win)
	case "settings", "clear", "delete", "link":
		err = s.changeHistoryContext(r.Context(), op, win, x, req)
		if err == nil {
			s.broker.Publish("history_changed", map[string]bool{"schedule": true})
			if op == "settings" && req.Auto && req.Action != "storage" {
				s.kickHistory(x.ID)
			}
		}
	case "sync":
		data, err = s.startHistory(x, req, win, false)
	case "export":
		s.exportHistory(w, x, win, req)
		return
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		historyError(w, err)
		return
	}
	writeOKJSON(w, 200, data)
}

// Look up only the requested account. Enrollment and its rows must come from
// one vault snapshot. Unlike the accounts listing this never probes a job lock.
func (s *Server) readAccountHistory(ctx context.Context, op, win string, req historyRequest) (any, error) {
	cfg, _, err := s.opts.Store.Load()
	if err != nil {
		return nil, err
	}
	a := req.Account
	configured := false
	for _, profile := range cfg.Profiles {
		if accountKey(profile.Username) == a {
			configured = true
			break
		}
	}
	var data any
	err = s.historyRead(ctx, func(tx *sql.Tx) error {
		p, err := getPolicy(tx, a)
		if err != nil {
			return err
		}
		// getPolicy also returns a default for unknown IDs. A stored account
		// remains readable after its last profile has been archived.
		if !configured && (p.User == "" || accountKey(p.User) != a) {
			return errHistoryChanged
		}
		if op == "preview" {
			counts := map[string]int{}
			now := time.Now()
			for k, n := range req.Months {
				if !validKind(k) || n < 0 || n > 48 {
					return errParams
				}
				var count int
				since := p.incrementalSince(k)
				if err = tx.QueryRowContext(ctx, "SELECT count(*)"+promotableSQL, win, a, k, cutoff(n, now), since, since).Scan(&count); err != nil {
					return err
				}
				counts[k] = count
			}
			data = counts
			return nil
		}
		if !validKind(req.Filter.Kind) {
			return errParams
		}
		switch op {
		case "records":
			data, err = listRecords(tx, a, win, req.Filter)
		case "statistics":
			data, err = statistics(tx, a, win, req.Filter)
		case "snapshots":
			if req.Action == "recent" {
				data, err = recentPair(tx, a, win, req.Filter)
			} else {
				data, err = compareRows(tx, a, win, req.First, req.Second)
			}
		default:
			return errParams
		}
		return err
	})
	return data, err
}

func compareRows(tx *sql.Tx, a, win, first, second string) (any, error) {
	q, args := queryRows(a, win, historyFilter{Kind: "snapshots"})
	rs, err := tx.Query("SELECT data"+q+" AND id IN (?,?) ORDER BY stamp", append(args, first, second)...)
	if err != nil {
		return nil, err
	}
	var pair []historyRow
	if err = scanRecordRows(rs, func(r historyRow) error { pair = append(pair, r); return nil }); err != nil {
		return nil, err
	}
	if len(pair) != 2 || pair[0].Key != first {
		return nil, errParams
	}
	d, err := ipgw.CompareTrafficSnapshots(pair[0].reading(a), pair[1].reading(a))
	if err != nil {
		return nil, errParams
	}
	var resets int
	if err = tx.QueryRow("SELECT count(*) FROM (SELECT value, lag(value) OVER (ORDER BY stamp) AS prior"+q+" AND src=? AND stamp BETWEEN ? AND ?) WHERE value<prior", append(args, pair[0].Source, pair[0].At, pair[1].At)...).Scan(&resets); err != nil {
		return nil, err
	}
	if resets != 0 {
		return nil, errParams
	}
	return d, nil
}

func (s *Server) releaseWindow(win string) error {
	if win == "" {
		return nil
	}
	s.stopWindow(win)
	// Never attach (or take a write lock on) the persistent database just
	// to close a window. A broken vault must not prevent local cleanup.
	ctx := context.Background()
	a := &s.archive
	if err := a.lock(ctx); err != nil {
		return err
	}
	defer a.unlock()
	if a.closed {
		return nil
	}
	c, err := a.memory(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	tx, err := c.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("DELETE FROM staged WHERE win=?; DELETE FROM window_coverage WHERE win=?; INSERT OR REPLACE INTO closed_windows VALUES(?,?)", win, win, win, time.Now().Add(24*time.Hour).Unix()); err != nil {
		return err
	}
	return tx.Commit()
}
