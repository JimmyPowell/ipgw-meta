package webui

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

// A single in-memory connection owns window-local results. Only the attached
// private database survives a restart. Never keep it locked during network I/O.
type archive struct {
	once       sync.Once
	gate       chan struct{}
	mem        *sql.DB
	closed     bool
	migrated   bool
	seen       bool
	generation atomic.Uint64
	temporary  atomic.Bool
	cleanup    atomic.Bool
	warning    atomic.Pointer[string]
}

// Schedule-only edits rotate the public revision but leave the record generation intact.
func (p policy) recordsRevision() string {
	if p.DataRevision != "" {
		return p.DataRevision
	}
	return p.Revision
}
func (p policy) accepts(rev string) bool {
	return rev == p.Revision || rev == "manual:"+p.recordsRevision()
}

type policy struct {
	// Status only. The single-use intent is held exclusively in the granting process.
	Backfill      string            `json:"backfill_status,omitempty"`
	DataRevision  string            `json:"data_revision,omitempty"`
	User          string            `json:"user,omitempty"`
	Revision      string            `json:"revision"`
	Months        map[string]int    `json:"months"` // missing = disabled, 0 = unlimited
	Since         map[string]string `json:"since"`
	Archived      bool              `json:"archived"`
	Profile       string            `json:"profile,omitempty"`
	Binding       string            `json:"-"`
	Auto          bool              `json:"auto"`
	Hours         int               `json:"hours"`
	Next          int64             `json:"next,omitempty"`
	OfficialAt    int64             `json:"official_at,omitempty"`
	Daily         int64             `json:"daily,omitempty"`
	Pause         string            `json:"pause,omitempty"`
	Scope         string            `json:"scope,omitempty"`
	PauseReason   string            `json:"pause_reason,omitempty"`
	WakeRetry     bool              `json:"wake_retry,omitempty"`
	WaitingManual bool              `json:"waiting_manual,omitempty"`
	authority     string
	rejected      uint64
	wakeUsed      bool
	Failures      int `json:"failures,omitempty"`
}
type storedPolicy struct {
	policy
	SourceHash string `json:"source_hash,omitempty"`
	Authority  string `json:"authority,omitempty"`
	Rejected   uint64 `json:"rejected,omitempty"`
	WakeUsed   bool   `json:"wake_used,omitempty"`
}

var kinds = []string{"usage", "bills", "recharges", "snapshots", "daily"}

func validKind(k string) bool {
	for _, v := range kinds {
		if k == v {
			return true
		}
	}
	return false
}
func accountKey(user string) string { return digest("account-v1", user) }
func (s *Server) historyPath() string {
	dir, file, _, _ := s.resolvedConfigPaths()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "history", digest(filepath.Clean(file))[:16], "history.db")
}
func privateHistoryDirs(path string, create bool) error {
	if create {
		if err := config.EnsurePrivateDirectory(filepath.Dir(filepath.Dir(filepath.Dir(path)))); err != nil {
			return err
		}
	}
	for _, dir := range []string{filepath.Dir(filepath.Dir(path)), filepath.Dir(path)} {
		if create {
			if err := config.EnsurePrivateDirectory(dir); err != nil {
				return err
			}
		}
		st, err := os.Lstat(dir)
		if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return errInvalidHistory
		}
	}
	return nil
}

func privatePath(path string, create bool) error {
	if err := privateHistoryDirs(path, create); err != nil {
		return err
	}
	if create {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err == nil {
			if err = f.Close(); err != nil {
				return err
			}
		} else if !os.IsExist(err) {
			return err
		}
	}
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() {
		return errInvalidHistory
	}
	if create {
		return config.RestrictPrivateFile(path, 0600)
	}
	return nil
}

const columns = `a TEXT NOT NULL,k TEXT NOT NULL,id TEXT NOT NULL,d TEXT NOT NULL,stamp TEXT NOT NULL,value INTEGER NOT NULL,num TEXT NOT NULL,ip TEXT NOT NULL,src TEXT NOT NULL,data TEXT NOT NULL`
const schema = `
 CREATE TABLE IF NOT EXISTS vault.accounts(a TEXT PRIMARY KEY,body TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS vault.records(` + columns + `,PRIMARY KEY(a,k,id)) WITHOUT ROWID;
 CREATE INDEX IF NOT EXISTS vault.dates ON records(a,k,d,stamp);
 CREATE INDEX IF NOT EXISTS vault.series ON records(a,k,src,stamp);
 CREATE TABLE IF NOT EXISTS vault.reduced(a TEXT PRIMARY KEY,body TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS vault.jobs(a TEXT PRIMARY KEY,owner TEXT,until_ms INTEGER,body TEXT);
 CREATE TABLE IF NOT EXISTS vault.coverage(a TEXT,k TEXT,body TEXT,PRIMARY KEY(a,k));
 CREATE TABLE IF NOT EXISTS vault.migrations(id TEXT PRIMARY KEY);
 PRAGMA vault.user_version=1;`

func encoded(v any) string { b, _ := json.Marshal(v); return string(b) }
func getPolicy(tx *sql.Tx, a string) (policy, error) {
	var raw string
	err := tx.QueryRow("SELECT body FROM vault.accounts WHERE a=?", a).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return policy{Revision: digest(a, "new"), Hours: 6, Months: map[string]int{}, Since: map[string]string{}}, nil
	}
	var p storedPolicy
	if err != nil {
		return policy{}, err
	}
	if json.Unmarshal([]byte(raw), &p) != nil || p.Months == nil || p.Since == nil {
		return policy{}, errInvalidHistory
	}
	p.Binding = p.SourceHash
	p.authority, p.rejected, p.wakeUsed = p.Authority, p.Rejected, p.WakeUsed
	return p.policy, nil
}
func savePolicy(tx *sql.Tx, a string, p policy) error {
	p.WaitingManual = false
	_, err := tx.Exec("INSERT OR REPLACE INTO vault.accounts VALUES(?,?)", a, encoded(storedPolicy{
		policy: p, SourceHash: p.Binding, Authority: p.authority, Rejected: p.rejected, WakeUsed: p.wakeUsed,
	}))
	return err
}
func cutoff(n int, now time.Time) string {
	if n == 0 {
		return ""
	}
	t := now.In(campusTime)
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, campusTime).AddDate(0, 1-n, 0).Format("2006-01-02")
}

// Coverage ends at the successful query, not the date of the newest
// payment. Months of zero payment are possible after that last record.
func (c *coverageInfo) clip(floor string) bool {
	if floor == "" {
		return true
	}
	if c.Updated <= 0 || localDay(time.Unix(c.Updated, 0)) < floor {
		return false
	}
	if c.From != "" && c.From < floor {
		c.From = floor
		if c.To < floor {
			c.To = ""
		}
		// Any pages dropped by expiry no longer support a resumed full pull.
		c.First, c.Last = "", ""
		c.Page = 0
	}
	return true
}

func pruneCoverage(tx *sql.Tx, a, k, floor string) error {
	var raw string
	err := tx.QueryRow("SELECT body FROM vault.coverage WHERE a=? AND k=?", a, k).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var item coverageInfo
	if json.Unmarshal([]byte(raw), &item) != nil {
		return errInvalidHistory
	}
	before := item
	if !item.clip(floor) {
		_, err = tx.Exec("DELETE FROM vault.coverage WHERE a=? AND k=?", a, k)
	} else if before != item {
		_, err = tx.Exec("UPDATE vault.coverage SET body=? WHERE a=? AND k=?", encoded(item), a, k)
	}
	return err
}

func pruneRecords(tx *sql.Tx, a string, p policy, now time.Time) error {
	for _, k := range kinds {
		n, enabled := p.Months[k]
		if !enabled {
			if _, err := tx.Exec("DELETE FROM vault.coverage WHERE a=? AND k=?", a, k); err != nil {
				return err
			}
			if _, err := tx.Exec("DELETE FROM vault.records WHERE a=? AND k=?", a, k); err != nil {
				return err
			}
			continue
		}
		if n > 0 {
			if err := pruneCoverage(tx, a, k, cutoff(n, now)); err != nil {
				return err
			}
			// Malformed legacy dates stay visible in details, but cannot bypass expiry.
			if k == "bills" {
				if _, err := tx.Exec("DELETE FROM vault.records WHERE a=? AND k=? AND d='' AND date(json_extract(data,'$.observed')/1000,'unixepoch','+8 hours')<?", a, k, cutoff(n, now)); err != nil {
					return err
				}
			}
			if _, err := tx.Exec("DELETE FROM vault.records WHERE a=? AND k=? AND d<>'' AND d<?", a, k, cutoff(n, now)); err != nil {
				return err
			}
		}
	}
	return nil
}
func (s *Server) migrateTrends(tx *sql.Tx, path string) error {
	var count int
	if err := tx.QueryRow("SELECT count(*) FROM vault.migrations WHERE id='trend-v1'").Scan(&count); err != nil || count > 0 {
		return err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var f trendFile
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if !json.Valid(b) || dec.Decode(&f) != nil || f.Version != 1 || f.Profiles == nil {
		return errInvalidHistory
	}
	cfg, _, err := s.opts.Store.Load()
	if err != nil {
		return err
	}
	known := map[string]string{}
	for name, p := range cfg.Profiles {
		known[digest(path, name, p.Username)] = accountKey(p.Username)
	}
	for key, h := range f.Profiles {
		if !validRetention(h.Months) || h.Revision == "" {
			return errInvalidHistory
		}
		h.merge(nil, time.Now())
		h.Account = known[key]
		h.Original = key
		if h.Account == "" {
			h.Pending = true
		}
		if _, err = tx.Exec("INSERT OR IGNORE INTO vault.reduced VALUES(?,?)", key, encoded(h)); err != nil {
			return err
		}
	}
	_, err = tx.Exec("INSERT INTO vault.migrations VALUES('trend-v1')")
	return err
}

func readReduced(tx *sql.Tx, key string) (billHistory, error) {
	var raw string
	err := tx.QueryRow("SELECT body FROM vault.reduced WHERE a=?", key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return emptyHistory(key), nil
	}
	var h billHistory
	if err != nil {
		return h, err
	}
	if json.Unmarshal([]byte(raw), &h) != nil || !validRetention(h.Months) {
		return h, errInvalidHistory
	}
	h.merge(nil, time.Now())
	return h, nil
}
func (s *Server) updateHistory(scope billScope, edit func(*billHistory) error) (billHistory, error) {
	h := emptyHistory(scope.key)
	if s.archive.temporary.Load() {
		return h, errHistoryUnavailable
	}
	if scope.key == "" {
		return h, nil
	}
	err := s.historyTransaction(context.Background(), historyMode{create: edit != nil, write: edit != nil, once: true}, func(tx *sql.Tx) error {
		cfg, _, err := s.opts.Store.Load()
		if err != nil {
			return err
		}
		if cfg.Profiles[scope.profile].Username != scope.user {
			return errHistoryChanged
		}
		h, err = readReduced(tx, scope.key)
		if err != nil || edit == nil {
			return err
		}
		if err = edit(&h); err != nil {
			return err
		}
		h.Account = accountKey(scope.user)
		h.Original = scope.key
		h.merge(nil, time.Now())
		_, err = tx.Exec("INSERT OR REPLACE INTO vault.reduced VALUES(?,?)", scope.key, encoded(h))
		return err
	})
	return h, err
}
func (s *Server) pruneBillHistory() { s.reconcileHistory() }
func (s *Server) reconcileHistory() { s.reconcileProfiles("", "") }

// A deletion receipt identifies the affected history account even when its
// last profile was removed and archival has already cleared the binding.
func (s *Server) reconcileProfiles(account, deleted string) string {
	return s.reconcileSources(account, deleted, false)
}

// Legacy env/file consent can cross the upgrade boundary exactly once.
// Neither a restore nor ordinary reconciliation may mint new authority.
func (s *Server) migrateHistoryAuthority() {
	if s.bg == nil || !s.bg.legacy {
		return
	}
	if _, err := os.Lstat(s.historyPath()); err == nil {
		s.reconcileSources("", "", true)
	}
}
func (s *Server) reconcileSources(account, deleted string, migration bool) string {
	state, _ := s.reconcileSourcesContext(context.Background(), account, deleted, migration)
	return state
}

func (s *Server) reconcileSourcesContext(ctx context.Context, account, deleted string, migration bool) (state string, err error) {
	cfg, _, err := s.opts.Store.Load()
	if err != nil {
		return
	}
	live := map[string]bool{}
	for _, p := range cfg.Profiles {
		live[accountKey(p.Username)] = true
	}
	stopped := make(map[string]bool)
	err = s.historyWrite(ctx, false, func(tx *sql.Tx) error {
		state = ""
		clear(stopped)
		if err := prunePrivateWindows(tx, live, stopped); err != nil {
			return err
		}
		rows, err := tx.Query("SELECT a FROM vault.accounts")
		if err != nil {
			return err
		}
		var ids []string
		for rows.Next() {
			var id string
			if err = rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		rows.Close()
		for _, id := range ids {
			p, err := getPolicy(tx, id)
			if err != nil {
				return err
			}
			if len(p.Months) > 0 {
				if err = pruneRecords(tx, id, p, time.Now()); err != nil {
					return err
				}
			}
			source, exists := cfg.Profiles[p.Profile]
			removed := id == account && p.Auto && p.Profile == deleted && !exists
			switch {
			case !live[id] && !p.Archived && p.User != "":
				if _, err = tx.Exec("DELETE FROM staged WHERE a=?; DELETE FROM window_coverage WHERE a=?; DELETE FROM vault.jobs WHERE a=?", id, id, id); err != nil {
					return err
				}
				if removed {
					state = "archived"
				}
				stopped[id] = false
				p.Archived = true
				p.disableSync()
				p.DataRevision = ""
			case removed || p.Auto && p.Binding != "":
				authority, failure := s.historyAuthority(p, source)
				if p.authority == "" && !migration {
					failure = errAuthorizationChanged
				}
				if failure == nil && !removed {
					if p.authority == "" && authority != "" {
						p.authority = authority
						if err = savePolicy(tx, id, p); err != nil {
							return err
						}
					}
					continue
				}
				if !removed && errors.Is(failure, errCredentialsRejected) && p.PauseReason == "credentials_rejected" {
					continue
				}
				unavailable := errors.Is(failure, errAuthState) && s.historyExecutor(p) && p.Pause == ""
				if !removed && !unavailable && !errors.Is(failure, errAuthorizationChanged) && !errors.Is(failure, errCredentialsRejected) {
					continue
				}
				if removed {
					state = "paused"
				}
				if _, err = tx.Exec("DELETE FROM vault.jobs WHERE a=? AND json_extract(body,'$.automatic')=1", id); err != nil {
					return err
				}
				stopped[id] = true
				if unavailable || errors.Is(failure, errCredentialsRejected) {
					reason, message := historyAuthFailure(failure)
					p.pauseSync(reason, message)
				} else {
					p.Binding = ""
					message := "同步来源已变化，请重新授权"
					if !exists {
						message = "同步配置已删除，请重新授权"
					}
					p.pauseSync("reauthorize", message)
				}
				p.DataRevision = p.recordsRevision()
			default:
				continue
			}
			p.Revision = rand.Text()
			if err = savePolicy(tx, id, p); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	// Cancel after committing the revision change and releasing the DB lock.
	for id, autoOnly := range stopped {
		s.cancelHistory(id, autoOnly)
	}
	if len(stopped) > 0 {
		s.broker.Publish("history_changed", map[string]bool{"profiles": true})
	}
	return state, nil
}

// Include accounts with no durable policy. When another instance cleared data
// during an outage, compare the time of observation, not the settlement date.
func prunePrivateWindows(tx *sql.Tx, live, stopped map[string]bool) error {
	rs, err := tx.Query("SELECT a FROM staged UNION SELECT a FROM window_coverage")
	if err != nil {
		return err
	}
	var ids []string
	for rs.Next() {
		var id string
		if err = rs.Scan(&id); err != nil {
			rs.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err = rs.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		p, err := getPolicy(tx, id)
		if err != nil {
			return err
		}
		if !live[id] || p.Archived {
			if _, err = tx.Exec("DELETE FROM staged WHERE a=?; DELETE FROM window_coverage WHERE a=?", id, id); err != nil {
				return err
			}
			if stopped != nil {
				stopped[id] = false
			}
			continue
		}
		for k, boundary := range p.Since {
			t, err := time.ParseInLocation("2006-01-02 15:04:05.000000000", boundary, campusTime)
			if err != nil {
				continue
			}
			if _, err = tx.Exec("DELETE FROM staged WHERE recovered=1 AND a=? AND k=? AND json_extract(data,'$.observed')<=?", id, k, t.UnixMilli()); err != nil {
				return err
			}
		}
	}
	return nil
}
