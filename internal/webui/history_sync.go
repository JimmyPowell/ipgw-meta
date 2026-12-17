package webui

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
	"github.com/UnbalancedCat/ipgw-meta/internal/keepalive"
)

type historyProgress struct {
	allKinds    bool
	Backfill    bool   `json:"backfill_once,omitempty"`
	Account     string `json:"account"`
	ID          string `json:"id"`
	State       string `json:"state"`
	Kind        string `json:"kind"`
	Page        int    `json:"page"`
	Count       int    `json:"count"`
	Full        bool   `json:"full"`
	Automatic   bool   `json:"automatic"`
	DailyFailed bool   `json:"daily_failed,omitempty"`
	officialAt  int64
	Message     string `json:"message"`
	Updated     int64  `json:"updated"`
}
type historyTask struct {
	progress historyProgress
	cancel   context.CancelFunc
	window   string
}
type historyManager struct {
	// Optional per-server admission primitive. Configured before scheduling.
	acquire      func(string) (func(), error)
	backfills    map[string]string // account to grant revision, guarded by mu
	mu           sync.Mutex
	parent       context.Context
	jobs         map[string]historyTask
	wg           sync.WaitGroup
	interval     time.Duration
	waiting      bool
	waitRevision uint64
}

func (s *Server) serveHistory(parent context.Context) func() {
	h := &s.history
	ctx, cancel := context.WithCancel(parent)
	h.mu.Lock()
	h.parent = ctx
	h.mu.Unlock()
	events, unsubscribe := s.broker.Subscribe()
	h.wg.Add(1)
	go func() {
		defer h.wg.Done()
		defer unsubscribe()
		ticker := time.NewTicker(time.Minute)
		waiting := time.NewTicker(2 * time.Second)
		defer waiting.Stop()
		defer ticker.Stop()
		s.scheduleHistory()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.scheduleHistory()
			case <-waiting.C:
				s.retryWaitingHistory()
			case ev, ok := <-events:
				if !ok {
					return
				}
				if ev.Type == EventStatus {
					if st, ok := ExtractStatusPayload(ev.Data); ok {
						if v, ok := st.TrafficSnapshot(); ok {
							r := historyRow{Kind: "snapshots", Source: "gateway", At: stamp(v.ObservedAt), Date: localDay(v.ObservedAt), Value: v.Bytes, Observed: v.ObservedAt.UnixMilli()}
							r.Key = r.identity()
							s.observeHistory(v.Account, r)
						}
					}
				} else if ev.Type == EventDashboardData {
					if payload, ok := ev.Data.(map[string]any); ok {
						if v, ok := payload["summary"].(ipgw.AccountSummary); ok && v.Identity.Username != "" {
							s.observeHistory(accountKey(v.Identity.Username), packageRow(ctx, nil, v))
						}
					}
				}
			}
		}
	}()
	return func() { h.mu.Lock(); cancel(); h.mu.Unlock(); h.wg.Wait() }
}
func (s *Server) observeHistory(a string, r historyRow) {
	var p policy
	ctx := context.Background()
	var generation uint64
	if s.historyRead(ctx, func(tx *sql.Tx) error {
		generation = s.archive.generation.Load()
		var e error
		p, e = getPolicy(tx, a)
		return e
	}) == nil && !p.Archived && stored(p, r, false) {
		_ = s.writeHistory(ctx, a, p.Revision, "", []historyRow{r}, false, nil, "", generation)
	}
}
func (s *Server) prepareCapture(r *http.Request, profile string) func(any, app.DashboardSession) {
	win := windowID(r)
	ignore := func(any, app.DashboardSession) {}
	scope, e := s.billScope(profile)
	if e != nil {
		return ignore
	}
	a := accountKey(scope.user)
	var p policy
	var generation uint64
	if s.historyRead(r.Context(), func(tx *sql.Tx) error {
		generation = s.archive.generation.Load()
		var err error
		p, err = getPolicy(tx, a)
		return err
	}) != nil || p.Archived {
		return ignore
	}
	return func(data any, d app.DashboardSession) {
		curr, e := s.billScope(profile)
		if e != nil || curr.key != scope.key {
			return
		}
		rows := historyRows(data)
		if v, ok := data.(ipgw.AccountSummary); ok {
			if v.Identity.Username != scope.user || v.ObservedAt.IsZero() {
				return
			}
			rows = []historyRow{packageRow(r.Context(), d, v)}
		}
		_ = s.writeHistory(r.Context(), a, p.Revision, win, rows, false, nil, "", generation)
	}
}
func officialDue(p policy, now time.Time) bool {
	_, enabled := p.Months["daily"]
	return enabled && localDay(time.Unix(p.OfficialAt, 0)) != localDay(now)
}

func historyDue(p policy, now time.Time) bool {
	if !p.Auto || p.Archived || p.Pause != "" || p.Next > now.Unix() {
		return false
	}
	_, usage := p.Months["usage"]
	_, snapshots := p.Months["snapshots"]
	return usage || snapshots || officialDue(p, now) || localDay(time.Unix(p.Daily, 0)) != localDay(now)
}

func (s *Server) retryWaitingHistory() {
	h := &s.history
	h.mu.Lock()
	pending := h.waiting
	h.mu.Unlock()
	if pending {
		s.kickHistory("")
	}
}

func (s *Server) scheduleHistory() {
	s.reconcileHistory()
	s.kickHistory("")
}

// The first validation IS the due incremental sync. If another process owns
// the manual lease, only recheck local state while waiting for it to finish.
func (s *Server) kickHistory(account string) {
	// A targeted kick cannot discharge another account's pending retry.
	// A concurrent admission can also register a new wait during a full pass.
	h := &s.history
	h.mu.Lock()
	revision := h.waitRevision
	h.mu.Unlock()
	accounts, err := s.historyAccounts("")
	if err != nil {
		return
	}
	waiting := false
	for id, x := range accounts {
		p := x.Policy
		if !s.historyExecutor(p) || !historyDue(p, time.Now()) {
			continue
		}
		if p.WaitingManual {
			waiting = true
			continue
		}
		if account == "" || id == account {
			_, e := s.startHistory(x, historyRequest{Account: id, Revision: p.Revision, Profile: p.Profile, Consent: true}, "", true)
			switch {
			case errors.Is(e, errInProgress):
				waiting = true
			case e != nil && !errors.Is(e, context.Canceled) && !errors.Is(e, errHistoryChanged):
				s.historyStartFailure(x, e)
			}
		}
	}
	h.mu.Lock()
	if waiting {
		h.waiting = true
		h.waitRevision++
	} else if account == "" && h.waitRevision == revision {
		h.waiting = false
	}
	h.mu.Unlock()
}

// A failure before claiming the lease cannot use finishHistory. Only update
// a still-due grant, never a replacement policy or another client's task.
func (s *Server) historyStartFailure(x historyAccount, cause error) {
	h := &s.history
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.jobs[x.ID].progress.State == "running" || h.parent != nil && h.parent.Err() != nil {
		return
	}
	err := s.historyWrite(context.Background(), false, func(tx *sql.Tx) error {
		if x.generation != s.archive.generation.Load() || s.archive.temporary.Load() {
			return errHistoryChanged
		}
		q, err := getPolicy(tx, x.ID)
		if err != nil {
			return err
		}
		now := time.Now()
		if q.Revision != x.Policy.Revision || !s.historyExecutor(q) || !historyDue(q, now) {
			return errHistoryChanged
		}
		var leased bool
		if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM vault.jobs WHERE a=? AND until_ms>?)", x.ID, now.UnixMilli()).Scan(&leased); err != nil {
			return err
		}
		if leased {
			return errInProgress
		}
		if errors.Is(cause, errHistoryBusy) {
			q.deferHistory(now)
		} else {
			reason, message := historyAuthFailure(cause)
			switch {
			case errors.Is(cause, errHistoryLockUnavailable):
				reason, message = "lock_unavailable", "无法取得账号同步锁，请检查本机目录权限和文件锁支持后重试"
			case errors.Is(cause, errParams):
				reason, message = "reauthorize", "同步来源已变化，请重新授权"
			case reason == "":
				reason, message = "start_failed", "无法启动同步，请检查账号配置与本机存储后重试"
			}
			q.pauseSync(reason, message)
			q.DataRevision = q.recordsRevision()
			q.Revision = rand.Text()
		}
		return savePolicy(tx, x.ID, q)
	})
	// A storage fault is reported by the account read, not as a saved pause.
	if !errors.Is(err, errHistoryChanged) && !errors.Is(err, errInProgress) || s.archive.temporary.Load() {
		s.broker.Publish("history_changed", map[string]bool{"schedule": true})
	}
}

func (p *policy) deferHistory(now time.Time) {
	p.Failures++
	p.Next = now.Add(min(6*time.Hour, time.Minute*(5<<min(p.Failures-1, 7)))).Unix()
}

func claimHistory(tx *sql.Tx, p historyProgress) error {
	now := time.Now()
	result, err := tx.Exec("INSERT INTO vault.jobs VALUES(?,?,?,?) ON CONFLICT(a) DO UPDATE SET owner=excluded.owner,until_ms=excluded.until_ms,body=excluded.body WHERE until_ms<=?", p.Account, p.ID, now.Add(2*time.Minute).UnixMilli(), encoded(p), now.UnixMilli())
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n != 1 {
		return errInProgress
	}
	return err
}

func (s *Server) historyJobs(win string) map[string]historyProgress {
	jobs, _ := s.historyJobsContext(context.Background(), win)
	return jobs
}
func (s *Server) historyJobsContext(ctx context.Context, win string) (map[string]historyProgress, error) {
	h := &s.history
	h.mu.Lock()
	defer h.mu.Unlock()
	out := map[string]historyProgress{}
	for id, t := range h.jobs {
		if t.window == "" || t.window == win {
			out[id] = t.progress
		}
	}
	err := s.historyRead(ctx, func(tx *sql.Tx) error {
		rows, e := tx.Query("SELECT body FROM vault.jobs WHERE until_ms>?", time.Now().UnixMilli())
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var raw string
			var p historyProgress
			if rows.Scan(&raw) == nil && json.Unmarshal([]byte(raw), &p) == nil {
				out[p.Account] = p
			}
		}
		return rows.Err()
	})
	return out, err
}
func (s *Server) stopWindow(win string) {
	h := &s.history
	h.mu.Lock()
	defer h.mu.Unlock()
	for a, t := range h.jobs {
		if win != "" && t.window == win {
			t.cancel()
			delete(h.jobs, a)
		}
	}
}
func (s *Server) stopHistory(a string) { s.cancelHistory(a, false) }
func (s *Server) cancelHistory(a string, autoOnly bool) {
	h := &s.history
	h.mu.Lock()
	defer h.mu.Unlock()
	if t, ok := h.jobs[a]; ok && (!autoOnly || t.progress.Automatic) {
		t.cancel()
		delete(h.jobs, a)
	}
}

var errInProgress = errors.New("history task already in progress")
var errHistoryLockUnavailable = errors.New("history admission lock unavailable")

// A window-only pull has no persistent job row. Bridge its lifetime to
// the first durable lease without creating a history database or publishing
// the window's data. Existing durable jobs continue to use SQLite leases.
func (s *Server) enterHistory(id string) (func(), error) {
	if s.bg == nil || s.bg.path == "" {
		return func() {}, nil
	}
	// Opening and validating private files can be slow. Report a busy task
	// only if another holder actually denied the nonblocking lock attempt.
	acquire := s.history.acquire
	if acquire == nil {
		acquire = keepalive.TryAcquireAuthentication
	}
	release, err := acquire(s.bg.path + ".pull-" + digest(id)[:24])
	if errors.Is(err, keepalive.ErrBusy) {
		return nil, errInProgress
	}
	if err != nil {
		return nil, errHistoryLockUnavailable
	}
	return release, nil
}

func (s *Server) windowHistoryTask(a, job string) bool {
	if job == "" {
		return false
	}
	h := &s.history
	h.mu.Lock()
	defer h.mu.Unlock()
	t, ok := h.jobs[a]
	return ok && t.progress.ID == job && t.window != ""
}
func (s *Server) startHistory(x historyAccount, req historyRequest, win string, auto bool) (any, error) {
	h := &s.history
	h.mu.Lock()
	defer h.mu.Unlock()
	if x.generation != s.archive.generation.Load() {
		return nil, errHistoryChanged
	}
	if h.jobs == nil {
		h.jobs = map[string]historyTask{}
	}
	if req.Action == "cancel" {
		if len(x.Policy.Months) > 0 && req.First != "" {
			err := s.historyTx(true, func(tx *sql.Tx) error {
				var automatic bool
				err := tx.QueryRow("SELECT json_extract(body,'$.automatic') FROM vault.jobs WHERE a=? AND owner=?", x.ID, req.First).Scan(&automatic)
				if errors.Is(err, sql.ErrNoRows) {
					return nil
				}
				if err != nil {
					return err
				}
				q, err := getPolicy(tx, x.ID)
				if err != nil {
					return err
				}
				if automatic && !s.historyExecutor(q) {
					return errDesktopHistory
				}
				if _, err = tx.Exec("DELETE FROM vault.jobs WHERE a=? AND owner=?", x.ID, req.First); err != nil {
					return err
				}
				if automatic && q.Auto && q.Pause == "" {
					q.Next = time.Now().Add(time.Duration(q.Hours) * time.Hour).Unix()
					return savePolicy(tx, x.ID, q)
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
		}
		if t, ok := h.jobs[x.ID]; ok && (t.window == "" || t.window == win) && req.First == t.progress.ID {
			t.cancel()
		}
		return true, nil
	}
	if t, ok := h.jobs[x.ID]; ok && t.progress.State == "running" {
		return nil, errInProgress
	}
	if req.Action != "" {
		return nil, errParams
	}
	if req.Revision != x.Policy.Revision || x.Policy.Archived {
		return nil, errHistoryChanged
	}
	cfg, _, err := s.opts.Store.Load()
	if err != nil {
		return nil, err
	}
	src, exists := cfg.Profiles[req.Profile]
	if !exists || src.Username != x.User || (!validKind(req.Filter.Kind) && req.Filter.Kind != "") {
		return nil, errParams
	}
	binding := sourceBinding(req.Profile, src)
	if auto {
		if !x.Policy.Auto || x.Policy.authority == "" || x.Policy.Pause != "" || !s.historyExecutor(x.Policy) ||
			x.Policy.Profile != req.Profile || req.Password != "" || req.Full || req.Filter.Kind != "" {
			return nil, errHistoryChanged
		}
		if _, err := s.historyAuthority(x.Policy, src); err != nil {
			return nil, err
		}
	}
	if req.Password == "" && (!req.Consent || src.Credential.Provider == config.ProviderPrompt) {
		return nil, errParams
	}
	ctx := h.parent
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p := historyProgress{allKinds: req.Filter.Kind == "", Account: x.ID, ID: rand.Text(), State: "running", Kind: "snapshots", Automatic: auto, Full: req.Full, Updated: time.Now().Unix()}
	durable := len(x.Policy.Months) > 0
	ownerWin := win
	release, err := s.enterHistory(x.ID)
	if err != nil {
		return nil, err
	}
	// Recheck under the admission lock. A stale window request must not
	// overtake a policy grant whose first durable job has already started.
	err = s.historyTransaction(ctx, historyMode{write: durable}, func(tx *sql.Tx) error {
		if x.generation != s.archive.generation.Load() {
			return errHistoryChanged
		}
		current, e := getPolicy(tx, x.ID)
		if e != nil {
			return e
		}
		if current.Revision != req.Revision || auto && (!current.Auto || current.Pause != "" || current.Binding != binding || current.Next > time.Now().Unix()) {
			return errHistoryChanged
		}
		if !durable {
			return nil
		}
		if auto && current.Backfill == "waiting" {
			// Even if another instance gets the first lease, no subsequent
			// incremental run may turn into an unattended full pull.
			p.Backfill = req.Revision != "" && h.backfills[x.ID] == req.Revision
			current.Backfill = "incomplete"
			if e = savePolicy(tx, x.ID, current); e != nil {
				return e
			}
		}
		return claimHistory(tx, p)
	})
	if err != nil {
		release()
		return nil, err
	}
	if auto {
		delete(h.backfills, x.ID)
	}
	if durable {
		release()
		ownerWin = ""
	}
	ctx, cancel := context.WithCancel(ctx)
	h.jobs[x.ID] = historyTask{p, cancel, ownerWin}
	h.wg.Add(1)
	go func(p historyProgress) {
		defer h.wg.Done()
		defer cancel()
		err := s.runHistory(ctx, x, req, src, win, &p)
		if !durable {
			// Pass through an upstream cooldown without sharing private records.
			var limited interface{ RetryAfter() time.Duration }
			if errors.As(err, &limited) && s.windowHistoryTask(x.ID, p.ID) {
				_ = s.historyTx(false, func(tx *sql.Tx) error {
					if x.generation != s.archive.generation.Load() {
						return errHistoryChanged
					}
					q, e := getPolicy(tx, x.ID)
					if e != nil || q.Binding != binding || !historyDue(q, time.Now()) {
						return e
					}
					q.Next = time.Now().Add(max(limited.RetryAfter(), time.Minute)).Unix()
					return savePolicy(tx, x.ID, q)
				})
			}
			release()
		}
		s.finishHistory(x, p, err)
	}(p)
	return p, nil
}
func (s *Server) publishProgress(p historyProgress) {
	h := &s.history
	h.mu.Lock()
	t := h.jobs[p.Account]
	if t.progress.ID == p.ID {
		t.progress = p
		h.jobs[p.Account] = t
	}
	h.mu.Unlock()
	if t.window == "" && t.progress.ID == p.ID {
		s.broker.Publish("history_sync", p)
	}
}
func (s *Server) checkHistory(ctx context.Context, x historyAccount, name, binding string, p historyProgress) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cfg, _, err := s.opts.Store.Load()
	if err != nil {
		return err
	}
	src, ok := cfg.Profiles[name]
	if !ok || sourceBinding(name, src) != binding {
		return errHistoryChanged
	}
	if p.Automatic {
		if _, err := s.historyAuthority(x.Policy, src); err != nil {
			return err
		}
	}
	windowOnly := !p.Automatic && s.windowHistoryTask(x.ID, p.ID)
	return s.historyWrite(ctx, false, func(tx *sql.Tx) error {
		if x.generation != s.archive.generation.Load() {
			return errHistoryChanged
		}
		current, err := getPolicy(tx, x.ID)
		if err != nil {
			return err
		}
		if current.Archived {
			return errHistoryChanged
		}
		if p.Automatic {
			if current.Revision != x.Policy.Revision || !current.Auto || current.Pause != "" ||
				current.Binding != binding || current.authority != x.Policy.authority || current.rejected != x.Policy.rejected {
				return errHistoryChanged
			}
		} else if current.recordsRevision() != x.Policy.recordsRevision() {
			// Another instance granted storage while this pull was in flight.
			// It cannot adopt the original window or its ongoing requests.
			if windowOnly && len(current.Months) > 0 {
				return ctx.Err()
			}
			return errHistoryChanged
		}
		// A task may have been promoted from this window since its last
		// check. Never renew a lease already lost or taken by another client.
		if len(current.Months) != 0 {
			now := time.Now()
			res, err := tx.Exec("UPDATE vault.jobs SET until_ms=?,body=? WHERE a=? AND owner=? AND until_ms>?", now.Add(2*time.Minute).UnixMilli(), encoded(p), x.ID, p.ID, now.UnixMilli())
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n != 1 {
				return context.Canceled
			}
		}
		return ctx.Err()
	})
}

func (s *Server) finishHistory(x historyAccount, p historyProgress, err error) {
	p.Updated = time.Now().Unix()
	var limited interface{ RetryAfter() time.Duration }
	throttled := errors.As(err, &limited)
	reason, message := historyAuthFailure(err)
	switch {
	case err == nil && p.DailyFailed:
		p.State = "partial"
		p.Message = "官方日统计未更新，已保留本地数据"
	case err == nil:
		p.State = "done"
		p.Message = "同步完成"
		if p.Kind == "snapshots" {
			p.Message = "已记录套餐读数"
		}
	case reason != "":
		p.State = "paused"
		p.Message = message
	case errors.Is(err, context.Canceled):
		p.State = "canceled"
		p.Message = "已取消，保留已获取记录"
	case throttled:
		p.State = "partial"
		p.Message = "自助服务暂时限流，进度已保留。建议 " + time.Now().Add(limited.RetryAfter()).In(campusTime).Format("01-02 15:04:05") + " 后继续"
	case errors.Is(err, errHistoryBusy):
		p.State = "partial"
		p.Message = "历史存储繁忙，请稍后重试"
	case keepalive.Retryable(err):
		p.State = "partial"
		p.Message = "网络暂不可用，已保留进度"
	case errors.Is(err, errHistoryChanged):
		p.State = "paused"
		p.Message = "账号或设置已变化"
	default:
		p.State = "paused"
		p.Message = "同步暂停，请检查自助服务认证、数据格式与存储空间"
	}
	if p.Backfill && err != nil {
		p.Message += "。历史未补齐，可手动继续"
	}
	h := &s.history
	h.mu.Lock()
	// Recovery also holds h.mu across switching the database generation.
	if x.generation != s.archive.generation.Load() {
		h.mu.Unlock()
		return
	}
	task, current := h.jobs[x.ID]
	current = current && task.progress.ID == p.ID
	durable := len(x.Policy.Months) > 0 || current && task.window == ""
	// A private job in a different tab may have held the admission
	// lock while this instance authorized synchronization.
	kick := current && !durable && h.waiting && err == nil
	if durable {
		e := s.historyWrite(context.Background(), false, func(tx *sql.Tx) error {
			kick = false
			result, e := tx.Exec("DELETE FROM vault.jobs WHERE a=? AND owner=?", x.ID, p.ID)
			if e != nil {
				return e
			}
			if n, _ := result.RowsAffected(); n != 1 {
				return nil
			}
			q, e := getPolicy(tx, x.ID)
			if e != nil || !q.Auto || q.Archived || q.Pause != "" {
				return e
			}
			now := time.Now()
			if !p.Automatic {
				if q.recordsRevision() != x.Policy.recordsRevision() {
					return nil
				}
				// A manual pull keeps its original record generation across
				// schedule changes. Respect an upstream limit before probing.
				if throttled {
					q.Next = max(q.Next, now.Add(max(limited.RetryAfter(), time.Minute)).Unix())
					return savePolicy(tx, x.ID, q)
				}
				if p.Full && err == nil && q.Backfill == "incomplete" && q.Revision == x.Policy.Revision && p.allKinds {
					q.Backfill = ""
					return savePolicy(tx, x.ID, q)
				}
				kick = current && !errors.Is(err, context.Canceled) && q.Revision != x.Policy.Revision && historyDue(q, now)
				return nil
			}
			if q.Revision != x.Policy.Revision || errors.Is(err, context.Canceled) {
				return nil
			}
			q.Next = now.Add(time.Duration(q.Hours) * time.Hour).Unix()
			if p.officialAt > 0 {
				q.OfficialAt = p.officialAt
			}
			switch {
			case err == nil:
				if p.Backfill {
					q.Backfill = ""
				}
				q.Daily = now.Unix()
				q.resetPause()
			case reason != "":
				q.pauseSync(reason, p.Message)
			case throttled || keepalive.Retryable(err) || errors.Is(err, errHistoryBusy):
				if throttled {
					q.Failures++
					q.Next = now.Add(max(limited.RetryAfter(), time.Minute)).Unix()
				} else {
					q.deferHistory(now)
				}
			default:
				q.pauseSync("", p.Message)
			}
			if q.Pause != "" {
				q.DataRevision = q.recordsRevision()
				q.Revision = rand.Text()
			}
			return savePolicy(tx, x.ID, q)
		})
		if e != nil {
			p.State = "paused"
			p.Message = "保存进度失败，请检查磁盘和权限"
			kick = false
		}
	}
	if current {
		task.progress = p
		h.jobs[x.ID] = task
	}
	h.mu.Unlock()
	if current && durable {
		s.broker.Publish("history_sync", p)
		s.broker.Publish("history_changed", map[string]bool{"schedule": true})
	}
	if kick {
		s.reconcileHistory()
		s.kickHistory(x.ID)
	}
}

type coverageInfo struct {
	Page     int    `json:"page"`
	First    string `json:"first,omitempty"`
	Last     string `json:"last,omitempty"`
	Updated  int64  `json:"updated"`
	Complete bool   `json:"complete"`
	From     string `json:"from,omitempty"`
	To       string `json:"to,omitempty"`
}

func (s *Server) runHistory(ctx context.Context, x historyAccount, req historyRequest, src config.Profile, win string, p *historyProgress) error {
	b := sourceBinding(req.Profile, src)
	check := func() error { return s.checkHistory(ctx, x, req.Profile, b, *p) }
	if err := check(); err != nil {
		return err
	}
	var dash app.DashboardSession
	var err error
	if p.Automatic {
		dash, err = s.automaticDashboard(ctx, x, req, src, check)
	} else {
		dash, err = s.historyDashboard(ctx, x, req, src, check)
	}
	if err != nil {
		return err
	}
	defer dash.Close()
	if err = check(); err != nil {
		return err
	}
	summary, err := dash.AccountSummary(ctx)
	if err != nil {
		return err
	}
	if summary.Identity.Username != x.User || summary.ObservedAt.IsZero() {
		return errHistoryChanged
	}
	if err = check(); err != nil {
		return err
	}
	// Turning off scheduling must not interrupt an in-flight manual query.
	writeRev := x.Policy.Revision
	if !p.Automatic {
		writeRev = "manual:" + x.Policy.recordsRevision()
	}
	save := func(rows []historyRow, full bool) error {
		return s.writeHistory(ctx, x.ID, writeRev, win, rows, full, nil, p.ID, x.generation)
	}
	if err = save([]historyRow{packageRow(ctx, dash, summary)}, false); err != nil {
		return err
	}
	interval := s.history.interval
	if interval == 0 {
		interval = time.Second
	}
	wait := func() error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(interval):
			return check()
		}
	}
	// The official series has no pagination. Never request it on every page,
	// or on behalf of a profile that only authorized automatic detail sync.
	scope := req.Filter.Kind
	wantDaily := scope == "" || scope == "usage" || scope == "daily"
	if p.Automatic {
		wantDaily = officialDue(x.Policy, time.Now())
	}
	if wantDaily {
		p.Kind = "daily"
		if err = wait(); err != nil {
			return err
		}
		days, dailyErr := dash.ListDailyTraffic(ctx)
		if err = check(); err != nil {
			return err
		}
		rows := historyRows(days)
		for _, r := range rows {
			if !r.validate() {
				dailyErr = errInvalidHistory
				break
			}
		}
		if dailyErr != nil {
			p.DailyFailed = true
			var limited interface{ RetryAfter() time.Duration }
			if scope == "daily" || p.Automatic && len(x.Policy.Months) == 1 || errors.As(dailyErr, &limited) || ipgw.IsCode(dailyErr, ipgw.CodeAuthentication) {
				return dailyErr
			}
			// A changed statistics page need not block independent reports.
		} else {
			if err = save(rows, p.Full); err != nil {
				return err
			}
			p.officialAt = time.Now().Unix()
			p.Count += len(rows)
			p.Page = 1
			p.Updated = p.officialAt
			s.publishProgress(*p)
		}
	}
	full := p.Full || p.Backfill
	for _, kind := range []string{"bills", "recharges", "usage"} {
		if req.Filter.Kind != "" && req.Filter.Kind != kind {
			continue
		}
		_, persist := x.Policy.Months[kind]
		if p.Automatic && (!persist || !p.Backfill && kind != "usage" && localDay(time.Unix(x.Policy.Daily, 0)) == localDay(time.Now())) {
			continue
		}
		p.Kind = kind
		p.Page = 0
		var prev coverageInfo
		if persist {
			err = s.historyRead(ctx, func(tx *sql.Tx) error {
				var raw string
				e := tx.QueryRow("SELECT body FROM vault.coverage WHERE a=? AND k=?", x.ID, kind).Scan(&raw)
				if errors.Is(e, sql.ErrNoRows) {
					return nil
				}
				if e != nil {
					return e
				}
				return json.Unmarshal([]byte(raw), &prev)
			})
			if err != nil {
				return err
			}
		}
		seq := usageSequence{}
		seen := make(map[string]bool)
		cursor := coverageInfo{}
		descending := true
		last := ""
		known := 0
		resume := full && prev.Page > 2 && !prev.Complete
		for n := 1; ; n++ {
			if n > 1000000 {
				return errInvalidHistory
			}
			if err = wait(); err != nil {
				return err
			}
			page := ipgw.PageRequest{Page: n}
			var data any
			switch kind {
			case "bills":
				data, err = dash.ListBills(ctx, page)
			case "recharges":
				data, err = dash.ListRecharges(ctx, page)
			case "usage":
				data, err = dash.ListUsageHistory(ctx, page)
			}
			if err != nil {
				return err
			}
			if err = check(); err != nil {
				return err
			}
			rows := historyRows(data)
			fingerprint := pageHash(rows)
			if resume && n == prev.Page {
				resume = false
				if fingerprint != prev.Last {
					n = 1
					continue
				}
				cursor = prev
			}
			if resume && n == 1 && fingerprint != prev.First {
				resume = false
			}
			repeated := seen[fingerprint]
			seen[fingerprint] = true
			count := len(rows)
			if repeated {
				rows = nil
			}
			for _, r := range rows {
				if r.Date == "" || last != "" && last < r.At {
					descending = false
				}
				last = r.At
				if r.Date != "" && (cursor.From == "" || r.Date < cursor.From) {
					cursor.From = r.Date
				}
				if r.Date > cursor.To {
					cursor.To = r.Date
				}
			}
			rows = seq.merge(rows)
			if !full && count == 10 && descending {
				all, err := s.allKnown(ctx, x.ID, win, rows)
				if err != nil {
					return err
				}
				if all {
					known++
				} else {
					known = 0
				}
			}
			if err = save(rows, full); err != nil {
				return err
			}
			p.Page = n
			p.Count += len(rows)
			p.Updated = time.Now().Unix()
			s.publishProgress(*p)
			if n == 1 {
				cursor.First = fingerprint
			}
			cursor.Page = n
			cursor.Last = fingerprint
			cursor.Updated = p.Updated
			cursor.Complete = count < 10 || repeated
			if p.Backfill && descending && count > 0 && last != "" && last < cutoff(x.Policy.Months[kind], time.Now()) {
				cursor.Complete = true
			}
			if (persist || win != "") && !resume && (full || !prev.Complete && cursor.Page >= prev.Page || cursor.Complete) {
				windowOnly := !p.Automatic && s.windowHistoryTask(x.ID, p.ID)
				err = s.historyWrite(ctx, false, func(tx *sql.Tx) error {
					if x.generation != s.archive.generation.Load() {
						return errHistoryChanged
					}
					current, e := historyWriter(tx, x.ID, writeRev, p.ID, windowOnly)
					if e != nil {
						return e
					}
					if _, saved := current.Months[kind]; !saved {
						_, e = tx.Exec("INSERT OR REPLACE INTO window_coverage SELECT ?,?,?,?,? WHERE NOT EXISTS(SELECT 1 FROM closed_windows WHERE win=?)", win, x.ID, kind, encoded(cursor), time.Now().Add(24*time.Hour).Unix(), win)
						return e
					}
					// A first storage grant can arrive between pages. Use
					// its current retention, never the initial request's.
					info := cursor
					floor := cutoff(current.Months[kind], time.Now())
					if !full {
						since, _, _ := strings.Cut(current.Since[kind], " ")
						floor = max(floor, since)
					}
					info.clip(floor)
					_, e = tx.Exec("INSERT OR REPLACE INTO vault.coverage VALUES(?,?,?)", x.ID, kind, encoded(info))
					return e
				})
				if err != nil {
					return err
				}
			}
			if cursor.Complete || known >= 2 || !full && n >= 5 {
				break
			}
			if resume && n == 1 {
				n = prev.Page - 1
			}
		}
	}
	return nil
}
func pageHash(rows []historyRow) string {
	values := make([]string, len(rows))
	for i, r := range rows {
		r.Observed = 0
		values[i] = encoded(r)
	}
	return digest(values...)
}
func (s *Server) allKnown(ctx context.Context, a, win string, rows []historyRow) (bool, error) {
	known := true
	err := s.historyRead(ctx, func(tx *sql.Tx) error {
		policy, err := getPolicy(tx, a)
		if err != nil {
			return err
		}
		for _, r := range rows {
			// Window-only rows cannot establish a durable checkpoint.
			_, saved := policy.Months[r.Kind]
			var n int
			if e := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM vault.records WHERE a=? AND k=? AND id=? UNION ALL SELECT 1 FROM staged WHERE win=? AND a=? AND k=? AND id=? AND recovered=0 AND NOT ?)", a, r.Kind, r.Key, win, a, r.Kind, r.Key, saved).Scan(&n); e != nil {
				return e
			}
			if n == 0 {
				known = false
				break
			}
		}
		return nil
	})
	return known, err
}
