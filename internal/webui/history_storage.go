package webui

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

var (
	errHistoryBusy        = errors.New("history database busy")
	errHistoryVersion     = errors.New("unsupported history database version")
	errHistoryAccess      = errors.New("history database not accessible")
	errHistoryUnavailable = errors.New("history storage unavailable")
	errHistoryEmpty       = errors.New("uninitialized history database")
)

func classifyHistoryError(err error) error {
	if errors.Is(err, os.ErrPermission) {
		return errHistoryAccess
	}
	var e *sqlite.Error
	if errors.As(err, &e) {
		switch e.Code() & 255 {
		case sqlite3.SQLITE_BUSY, sqlite3.SQLITE_LOCKED:
			return errHistoryBusy
		case sqlite3.SQLITE_READONLY, sqlite3.SQLITE_PERM, sqlite3.SQLITE_CANTOPEN:
			return errHistoryAccess
		case sqlite3.SQLITE_CORRUPT, sqlite3.SQLITE_NOTADB:
			return errInvalidHistory
		case sqlite3.SQLITE_IOERR, sqlite3.SQLITE_FULL:
			return errHistoryUnavailable
		}
	}
	return err
}

func historyWarning(err error) string {
	switch {
	case errors.Is(err, errHistoryAccess):
		return "无法读写历史存储，请检查目录和权限"
	case errors.Is(err, errHistoryVersion):
		return "历史数据库版本不兼容，请使用兼容的客户端"
	case errors.Is(err, errInvalidHistory):
		return "历史数据损坏或格式异常，请检查原文件"
	case errors.Is(err, errHistoryUnavailable):
		return "历史存储不可用，请检查原文件和磁盘空间"
	}
	return ""
}

func (a *archive) lock(ctx context.Context) error {
	a.once.Do(func() { a.gate = make(chan struct{}, 1) })
	select {
	case <-ctx.Done():
		return ctx.Err()
	case a.gate <- struct{}{}:
		return nil
	}
}
func (a *archive) unlock() { <-a.gate }

func (s *Server) closeHistory() {
	a := &s.archive
	_ = a.lock(context.Background())
	defer a.unlock()
	a.closed = true
	if a.mem != nil {
		_ = a.mem.Close()
		a.mem = nil
	}
}

// Creation permission is separate from transaction intent. A lease renewal
// or a guarded page write needs BEGIN IMMEDIATE even for an existing file.
// Streaming imports/exports and external edit callbacks must never replay.
type historyMode struct{ create, write, probe, once bool }

func (s *Server) historyTx(create bool, fn func(*sql.Tx) error) error {
	return s.historyTransaction(context.Background(), historyMode{create: create, write: true, once: true}, fn)
}
func (s *Server) historyRead(ctx context.Context, fn func(*sql.Tx) error) error {
	return s.historyTransaction(ctx, historyMode{once: true}, fn)
}
func (s *Server) historyWrite(ctx context.Context, create bool, fn func(*sql.Tx) error) error {
	return s.historyTransaction(ctx, historyMode{create: create, write: true}, fn)
}

func (s *Server) historyTransaction(ctx context.Context, mode historyMode, fn func(*sql.Tx) error) error {
	a := &s.archive
	if err := a.lock(ctx); err != nil {
		return err
	}
	defer a.unlock()
	if a.closed {
		return sql.ErrConnDone
	}
	temporary := a.temporary.Load()
	if temporary && mode.create && !mode.probe {
		return errHistoryUnavailable
	}
	if !temporary && mode.probe {
		return nil
	}
	var err error
	for attempt := 0; ; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		called := false
		err = classifyHistoryError(s.historyAttempt(ctx, mode, func(tx *sql.Tx) error {
			called = true
			return fn(tx)
		}))
		if err == nil {
			if mode.probe {
				a.generation.Add(1)
				a.temporary.Store(false)
				a.warning.Store(nil)
			}
			return nil
		}
		if !errors.Is(err, errHistoryBusy) && !errors.Is(err, errHistoryEmpty) {
			break
		}
		if attempt == 4 || called && mode.once {
			if errors.Is(err, errHistoryEmpty) {
				err = errInvalidHistory
			}
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After((20 * time.Millisecond) << attempt):
		}
	}
	if msg := historyWarning(err); msg != "" {
		a.warning.Store(&msg)
		a.temporary.Store(true)
	}
	return err
}

func (a *archive) memory(ctx context.Context) (*sql.Conn, error) {
	if a.mem == nil {
		db, e := sql.Open("sqlite", "file::memory:?_txlock=immediate")
		if e != nil {
			return nil, e
		}
		db.SetMaxOpenConns(1)
		_, e = db.ExecContext(ctx, `PRAGMA temp_store=MEMORY; PRAGMA busy_timeout=90;
    CREATE TABLE staged(`+columns+`,win TEXT,expires INTEGER,recovered INTEGER NOT NULL DEFAULT 0,PRIMARY KEY(win,a,k,id)) WITHOUT ROWID;
    CREATE INDEX expiry ON staged(expires);
    CREATE TABLE window_coverage(win TEXT,a TEXT,k TEXT,body TEXT,expires INTEGER,PRIMARY KEY(win,a,k));
    CREATE TABLE closed_windows(win TEXT PRIMARY KEY,expires INTEGER);`)
		if e != nil {
			db.Close()
			return nil, e
		}
		a.mem = db
	}
	return a.mem.Conn(ctx)
}

func (s *Server) historyAttempt(ctx context.Context, m historyMode, fn func(*sql.Tx) error) (err error) {
	a := &s.archive
	path, legacy := s.historyPath(), s.legacyPath()
	if a.temporary.Load() && !m.probe {
		path, legacy = "", ""
	}
	if !a.migrated && legacy != "" {
		if st, e := os.Lstat(legacy); e == nil {
			if !st.Mode().IsRegular() || st.Size() > 1<<20 {
				return errInvalidHistory
			}
			m.create, m.write = true, true
		} else if os.IsNotExist(e) {
			legacy = ""
		} else {
			return errHistoryAccess
		}
	} else {
		legacy = ""
	}

	db := ":memory:"
	fresh := true
	if path == "" && (m.create || m.probe) {
		return errHistoryAccess
	}
	if path != "" {
		_, e := os.Lstat(path)
		fresh = os.IsNotExist(e)
		if e != nil && !fresh {
			return errHistoryAccess
		}
		// Losing a previously seen vault is not permission to create a
		// replacement. ATTACH mode=rw also closes the Lstat/open race.
		if fresh && a.seen {
			return errHistoryUnavailable
		}
		if !fresh {
			a.seen = true
		}
		if !fresh || m.create {
			if err = privatePath(path, m.create && fresh); err != nil {
				return errHistoryAccess
			}
			a.seen = true
			abs, e := filepath.Abs(path)
			if e != nil {
				return errHistoryAccess
			}
			name := filepath.ToSlash(abs)
			if !strings.HasPrefix(name, "/") {
				name = "/" + name
			}
			db = (&url.URL{Scheme: "file", Path: name, RawQuery: "mode=rw"}).String()
		} else if m.probe {
			if err = probeHistoryDirectory(path); err != nil {
				return errHistoryAccess
			}
		}
	}
	// Finish bootstrapping a newly created file even if the request is
	// canceled. Otherwise the next process sees an unversioned empty file.
	setup := ctx
	if fresh && db != ":memory:" {
		setup = context.WithoutCancel(ctx)
	}
	c, err := a.memory(setup)
	if err != nil {
		return err
	}
	defer c.Close()
	if _, err = c.ExecContext(context.WithoutCancel(ctx), "ATTACH DATABASE ? AS vault", db); err != nil {
		return err
	}
	defer func() {
		if _, e := c.ExecContext(context.Background(), "DETACH DATABASE vault"); e != nil {
			// A possibly committed transaction must never be retried just
			// because detaching failed. Discard the whole memory connection.
			_ = c.Raw(func(any) error { return driver.ErrBadConn })
			_ = a.mem.Close()
			a.mem = nil
			err = errHistoryUnavailable
		}
	}()
	var version int
	if err = c.QueryRowContext(setup, "PRAGMA vault.user_version").Scan(&version); err != nil {
		return err
	}
	if version == 0 {
		if !fresh {
			return errHistoryEmpty
		}
		if err = createHistorySchema(setup, c); err != nil {
			return err
		}
	} else if version != 1 {
		return errHistoryVersion
	}
	if _, err = c.ExecContext(ctx, "PRAGMA vault.secure_delete=ON"); err != nil {
		return err
	}
	// modernc uses the configured lock mode only for write transactions.
	tx, err := c.BeginTx(ctx, &sql.TxOptions{ReadOnly: !m.write})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().Unix()
	if _, err = tx.Exec("DELETE FROM staged WHERE expires<?; DELETE FROM window_coverage WHERE expires<?; DELETE FROM closed_windows WHERE expires<?", now, now, now); err != nil {
		return err
	}
	// Treat a missing required table/column as schema damage. A generic
	// SQLITE_ERROR from an application statement is not evidence of damage.
	if db != ":memory:" {
		_, err = tx.Exec(`SELECT a,body FROM vault.accounts LIMIT 0;
            SELECT a,k,id,d,stamp,value,num,ip,src,data FROM vault.records LIMIT 0;
            SELECT a,body FROM vault.reduced LIMIT 0;
            SELECT a,owner,until_ms,body FROM vault.jobs LIMIT 0;
            SELECT a,k,body FROM vault.coverage LIMIT 0;
            SELECT id FROM vault.migrations LIMIT 0;`)
		if err != nil {
			var se *sqlite.Error
			if errors.As(err, &se) && se.Code()&255 == sqlite3.SQLITE_ERROR {
				return errInvalidHistory
			}
			return err
		}
	}
	if legacy != "" {
		if err = s.migrateTrends(tx, legacy); err != nil {
			return err
		}
	}
	if err = fn(tx); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if legacy != "" {
		a.migrated = true
		if err = os.Remove(legacy); err != nil && !os.IsNotExist(err) {
			a.cleanup.Store(true)
		}
	}
	return nil
}

func createHistorySchema(ctx context.Context, c *sql.Conn) error {
	tx, err := c.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(schema); err != nil {
		return err
	}
	return tx.Commit()
}

func probeHistoryDirectory(path string) error {
	if err := privateHistoryDirs(path, true); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	f, e := os.CreateTemp(dir, ".history-check-*")
	if e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Remove(f.Name())
}

func (s *Server) retryHistoryStorage(ctx context.Context) error {
	// Hold admission across recovery. A temporary task must not be able to
	// promote its staged rows after a successful probe. Freeze the visible
	// rows in-place without extending their expiry. Their coverage cannot
	// serve as a checkpoint for any future durable pull.
	h := &s.history
	h.mu.Lock()
	defer h.mu.Unlock()
	if !s.archive.temporary.Load() {
		return nil
	}
	cfg, _, err := s.opts.Store.Load()
	if err != nil {
		return err
	}
	live := map[string]bool{}
	for _, p := range cfg.Profiles {
		live[accountKey(p.Username)] = true
	}
	err = s.historyTransaction(ctx, historyMode{write: true, probe: true}, func(tx *sql.Tx) error {
		var result string
		if e := tx.QueryRow("PRAGMA vault.quick_check(1)").Scan(&result); e != nil {
			return e
		}
		if result != "ok" {
			return errInvalidHistory
		}
		var invalid int
		if e := tx.QueryRow("SELECT count(*) FROM vault.accounts WHERE NOT json_valid(body) OR json_type(body,'$.months') IS NOT 'object' OR json_type(body,'$.since') IS NOT 'object'").Scan(&invalid); e != nil {
			return e
		}
		if invalid > 0 {
			return errInvalidHistory
		}
		_, e := tx.Exec(`SAVEPOINT check_permissions;
            INSERT INTO vault.migrations VALUES(hex(randomblob(16)));
            ROLLBACK TO check_permissions; RELEASE check_permissions;
            UPDATE staged SET recovered=1 WHERE recovered=0;
            DELETE FROM window_coverage;`)
		if e != nil {
			return e
		}
		if e = prunePrivateWindows(tx, live, nil); e != nil {
			return e
		}
		// Release only this service's claims. A different process may already
		// hold a replacement lease for the same account.
		for id, job := range h.jobs {
			if job.window == "" && job.progress.ID != "" {
				if _, e = tx.Exec("DELETE FROM vault.jobs WHERE a=? AND owner=?", id, job.progress.ID); e != nil {
					return e
				}
			}
		}
		return nil
	})
	if err == nil {
		for id, job := range h.jobs {
			job.cancel()
			delete(h.jobs, id)
		}
	}
	return err
}
