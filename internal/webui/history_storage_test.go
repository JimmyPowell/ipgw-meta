package webui

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
)

func storageCall(s *Server, op string) *httptest.ResponseRecorder {
	method := "GET"
	if op != "accounts" {
		method = "POST"
	}
	req := httptest.NewRequest(method, historyPrefix+op, strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-History-Window", "synthetic-history-window")
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)
	return w
}

func TestHistoryStorageLockProcess(t *testing.T) {
	dir := os.Getenv("IPGW_TEST_HISTORY_TEMP_DIR")
	if dir == "" {
		return
	}
	s := testBillServer(t, dir, newFakeStore(), &fakeGateway{})
	defer s.closeHistory()
	err := s.historyTx(false, func(tx *sql.Tx) error {
		// The lease must already be taken before this first read. The
		// parent can read at the same time but cannot enter a write callback.
		var n int
		if err := tx.QueryRow("SELECT count(*) FROM vault.accounts").Scan(&n); err != nil {
			return err
		}
		if n != 1 {
			return errors.New("child missing parent data")
		}
		fmt.Fprintln(os.Stdout, "locked")
		_, e := bufio.NewReader(os.Stdin).ReadString('\n')
		if e != nil {
			return e
		}
		_, e = tx.Exec("INSERT INTO vault.migrations VALUES('child')")
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestHistoryStorageTwoProcesses(t *testing.T) {
	dir := privateTestDir(t)
	s := testBillServer(t, dir, newFakeStore(), &fakeGateway{})
	defer s.closeHistory()
	applyHistoryGrant(t, s, historyRequest{Action: "storage", Months: map[string]int{"recharges": 12}}, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestHistoryStorageLockProcess$")
	child.Env = append(os.Environ(), "IPGW_TEST_HISTORY_TEMP_DIR="+dir)
	input, e := child.StdinPipe()
	if e != nil {
		t.Fatal(e)
	}
	output, e := child.StdoutPipe()
	if e != nil {
		t.Fatal(e)
	}
	if e = child.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { input.Close(); _ = child.Wait() }()
	if line, e := bufio.NewReader(output).ReadString('\n'); e != nil || strings.TrimSpace(line) != "locked" {
		t.Fatal("missing child lock", e)
	}
	if err := s.releaseWindow("private"); err != nil {
		t.Fatalf("closing a window should not require a vault write lock: %v", err)
	}
	if len(activeHistory(t, s).Policy.Months) != 1 {
		t.Fatal("independent read was blocked")
	}
	called := 0
	write := func(tx *sql.Tx) error {
		called++
		_, e := tx.Exec("INSERT INTO vault.migrations VALUES('parent')")
		return e
	}
	short, stop := context.WithTimeout(ctx, 40*time.Millisecond)
	defer stop()
	if e = s.historyWrite(short, false, write); !errors.Is(e, context.DeadlineExceeded) || called != 0 {
		t.Fatal("cancellation or premature write", e, called)
	}
	w := storageCall(s, "accounts")
	if w.Code != 503 || !strings.Contains(w.Body.String(), "storage_busy") || s.archive.temporary.Load() {
		t.Fatal("busy should only prompt a retry", w.Code)
	}
	done := make(chan error, 1)
	go func() {
		time.Sleep(150 * time.Millisecond)
		_, e := fmt.Fprintln(input, "commit")
		done <- e
	}()
	if e = s.historyWrite(ctx, false, write); e != nil || called != 1 {
		t.Fatal("retry did not complete exactly once", e, called)
	}
	if e = <-done; e != nil {
		t.Fatal(e)
	}
	if e = child.Wait(); e != nil {
		t.Fatal(e)
	}
	sentinel := errors.New("rollback")
	if e = s.historyTx(false, func(tx *sql.Tx) error {
		if _, e := tx.Exec("INSERT INTO vault.migrations VALUES('rolled-back')"); e != nil {
			return e
		}
		return sentinel
	}); !errors.Is(e, sentinel) {
		t.Fatal(e)
	}
	if e = s.historyRead(ctx, func(tx *sql.Tx) error {
		var n int
		if e := tx.QueryRow("SELECT count(*) FROM vault.migrations").Scan(&n); e != nil {
			return e
		}
		if n != 2 {
			return errors.New("commit lost or rollback incomplete")
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
}

func TestHistoryStorageRecoveryProbe(t *testing.T) {
	s := testBillServer(t, privateTestDir(t), newFakeStore(), &fakeGateway{})
	x := applyHistoryGrant(t, s, historyRequest{Action: "storage", Months: map[string]int{"daily": 12}}, nil)
	now := time.Now()
	makeRow := func(offset int) []historyRow {
		return historyRows([]ipgw.DailyTraffic{{Date: localDay(now.AddDate(0, 0, offset)), TrafficBytes: 42}})
	}
	if e := s.saveRows(x.ID, x.Policy.Revision, "test", makeRow(-2), false); e != nil {
		t.Fatal(e)
	}
	path := s.historyPath()
	old := path + ".original"
	if e := os.Rename(path, old); e != nil {
		t.Fatal(e)
	}
	for _, op := range []string{"accounts", "retry-storage"} {
		w := storageCall(s, op)
		if !s.archive.temporary.Load() || op == "accounts" && !strings.Contains(w.Body.String(), `"storage":"temporary"`) || op == "retry-storage" && w.Code != 503 {
			t.Fatal("missing vault was silently recreated", op, w.Code)
		}
		if _, e := os.Stat(path); !errors.Is(e, os.ErrNotExist) {
			t.Fatal("replacement vault created")
		}
	}
	tmp := activeHistory(t, s)
	if tmp.Policy.Auto || len(tmp.Policy.Months) > 0 {
		t.Fatal("temporary mode retained scheduler")
	}
	if e := s.saveRows(x.ID, tmp.Policy.Revision, "test", makeRow(-1), false); e != nil {
		t.Fatal(e)
	}
	if e := s.changeHistory("settings", "test", tmp, historyRequest{Revision: tmp.Policy.Revision, Action: "storage", Months: map[string]int{"daily": 24}}); !errors.Is(e, errHistoryUnavailable) {
		t.Fatal(e)
	}
	if e := os.Rename(old, path); e != nil {
		t.Fatal(e)
	}
	if w := storageCall(s, "retry-storage"); w.Code != 200 || s.archive.temporary.Load() {
		t.Fatal("failed to reopen", w.Code)
	}
	if e := s.writeHistory(context.Background(), x.ID, x.Policy.Revision, "test", makeRow(-1), false, nil, "", tmp.generation); !errors.Is(e, errHistoryChanged) {
		t.Fatal("temporary response arrived after recovery", e)
	}
	restored := activeHistory(t, s)
	if restored.Count != 1 || restored.Policy.Revision != x.Policy.Revision {
		t.Fatal("wrong policy or temporary data persisted")
	}
	if e := s.saveRows(x.ID, x.Policy.Revision, "test", makeRow(0), false); e != nil {
		t.Fatal(e)
	}
	if activeHistory(t, s).Count != 2 {
		t.Fatal("post-recovery query not stored")
	}
	if e := s.historyRead(context.Background(), func(tx *sql.Tx) error {
		var n int
		if e := tx.QueryRow("SELECT count(*) FROM staged").Scan(&n); e != nil {
			return e
		}
		if n != 1 {
			return errors.New("recovery dropped private rows")
		}
		if e := tx.QueryRow("SELECT count(*) FROM staged WHERE recovered=0").Scan(&n); e != nil {
			return e
		}
		if n != 0 {
			return errors.New("temporary data remained eligible for opt-in")
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	s.closeHistory()
	if s.archive.mem != nil {
		t.Fatal("open memory database")
	}
	if _, e := s.historyAccounts("test"); !errors.Is(e, sql.ErrConnDone) {
		t.Fatal("closed store reopened", e)
	}
}

func TestHistoryStorageUnsupportedDatabase(t *testing.T) {
	for _, version := range []int{0, 2} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			s := testBillServer(t, privateTestDir(t), newFakeStore(), &fakeGateway{})
			defer s.closeHistory()
			path := s.historyPath()
			if e := privatePath(path, true); e != nil {
				t.Fatal(e)
			}
			db, e := sql.Open("sqlite", path)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = db.Exec("CREATE TABLE untouched(x); PRAGMA user_version=" + fmt.Sprint(version)); e != nil {
				t.Fatal(e)
			}
			db.Close()
			raw, e := os.ReadFile(path)
			if e != nil {
				t.Fatal(e)
			}
			reason := "损坏"
			if version > 1 {
				reason = "版本不兼容"
			}
			if w := storageCall(s, "accounts"); w.Code != 200 || !strings.Contains(w.Body.String(), reason) {
				t.Fatal("missing storage diagnosis", version, w.Code)
			}
			if w := storageCall(s, "retry-storage"); w.Code != 503 || !strings.Contains(w.Body.String(), reason) {
				t.Fatal("bad probe", version, w.Code)
			}
			after, e := os.ReadFile(path)
			if e != nil || string(raw) != string(after) {
				t.Fatal("unrecognized database changed", e)
			}
		})
	}
}

func TestHistoryStorageCleanupWarning(t *testing.T) {
	s := testBillServer(t, privateTestDir(t), newFakeStore(), &fakeGateway{})
	defer s.closeHistory()
	legacy := s.legacyPath()
	if e := os.MkdirAll(filepath.Dir(legacy), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(legacy, []byte(encoded(trendFile{Version: 1, Profiles: map[string]billHistory{}})), 0600); e != nil {
		t.Fatal(e)
	}
	if e := s.historyTx(false, func(tx *sql.Tx) error {
		// Simulate an OS denying cleanup after a successful migration.
		if e := os.Rename(legacy, legacy+".moved"); e != nil {
			return e
		}
		if e := os.Mkdir(legacy, 0700); e != nil {
			return e
		}
		return os.WriteFile(filepath.Join(legacy, "blocked"), nil, 0600)
	}); e != nil {
		t.Fatal(e)
	}
	w := storageCall(s, "accounts")
	if w.Code != 200 || s.archive.temporary.Load() || !strings.Contains(w.Body.String(), "清理失败") {
		t.Fatal("cleanup failure invalidated committed migration")
	}
}

func TestHistoryStorageCoverageRetention(t *testing.T) {
	s := testBillServer(t, privateTestDir(t), newFakeStore(), &fakeGateway{})
	defer s.closeHistory()
	now := time.Now()
	window := "test"
	x := activeHistory(t, s)
	info := coverageInfo{From: cutoff(36, now), To: cutoff(6, now), Complete: true, Updated: now.Unix(), Page: 7, First: "first", Last: "last"}
	if e := s.historyTx(false, func(tx *sql.Tx) error {
		_, e := tx.Exec("INSERT INTO window_coverage VALUES(?,?,?,?,?)", window, x.ID, "recharges", encoded(info), now.Add(time.Hour).Unix())
		return e
	}); e != nil {
		t.Fatal(e)
	}
	check := func(floor string) {
		t.Helper()
		if e := s.historyRead(context.Background(), func(tx *sql.Tx) error {
			data, e := statistics(tx, x.ID, window, historyFilter{Kind: "recharges"})
			if e != nil {
				return e
			}
			var got *coverageInfo
			if e = json.Unmarshal([]byte(encoded(data.(map[string]any)["coverage"])), &got); e != nil {
				return e
			}
			if floor == "" && got != nil || floor != "" && (got == nil || got.From != floor || got.Updated != info.Updated || got.Last != "" || !got.Complete) {
				t.Fatalf("incorrect coverage %+v, expected from %q", got, floor)
			}
			return nil
		}); e != nil {
			t.Fatal(e)
		}
	}
	for _, months := range []int{12, 3, 24} {
		x = applyHistoryGrant(t, s, historyRequest{Action: "storage", Months: map[string]int{"recharges": months}}, nil)
		if months == 24 {
			months = 3
		}
		check(cutoff(months, now))
	}
	if e := s.changeHistory("clear", window, x, historyRequest{Revision: x.Policy.Revision, Filter: historyFilter{Kind: "recharges"}}); e != nil {
		t.Fatal(e)
	}
	check("")
}

type historyPaymentGateway struct {
	*historyLoginSource
	first, second []ipgw.RechargeRecord
}
type historyPayments struct {
	*sampleDashboard
	rows []ipgw.RechargeRecord
}

func (g *historyPaymentGateway) OpenDashboard(ctx context.Context, opts app.DashboardOptions) (app.DashboardSession, error) {
	if _, e := g.historyLoginSource.OpenDashboard(ctx, opts); e != nil {
		return nil, e
	}
	rows := g.first
	if g.opened.Load() > 1 {
		rows = g.second
	}
	return &historyPayments{g.d, rows}, nil
}
func (d *historyPayments) ListRecharges(context.Context, ipgw.PageRequest) ([]ipgw.RechargeRecord, error) {
	return d.rows, nil
}

func TestHistoryStorageWindowGrant(t *testing.T) {
	for _, tc := range []struct {
		window string
		auto   bool
		action string
		want   string
	}{
		{"test", false, "", "already,manual"},
		{"other", false, "", "already"},
		{"test", true, "", "already,auto,manual"},
		{"other", true, "", "already,auto"},
		{"test", false, "clear", ""},
		{"test", false, "shorten", "already"},
		{"test", false, "cancel", "already"},
	} {
		t.Run(fmt.Sprintf("%s/auto-%v/%s", tc.window, tc.auto, tc.action), func(t *testing.T) {
			s, _, g, grant := historyDesktopFixture(t)
			defer s.closeHistory()
			g.manual, g.release = make(chan struct{}), make(chan struct{})
			defer func() {
				select {
				case <-g.release:
				default:
					close(g.release)
				}
				s.history.wg.Wait()
			}()
			now := time.Now().In(campusTime)
			row := func(id string, months int) ipgw.RechargeRecord {
				return ipgw.RechargeRecord{ID: id, PaidAt: time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, campusTime).AddDate(0, months, 0), Amount: &ipgw.Money{MinorUnits: 123, Currency: "CNY"}}
			}
			s.opts.Gateway = &historyPaymentGateway{g, []ipgw.RechargeRecord{row("manual", -1), row("expired", -8)}, []ipgw.RechargeRecord{row("auto", 0)}}
			x := activeHistory(t, s)
			for window, id := range map[string]string{"test": "already", "other": "private"} {
				if e := s.saveRows(x.ID, x.Policy.Revision, window, historyRows([]ipgw.RechargeRecord{row(id, 0)}), false); e != nil {
					t.Fatal(e)
				}
			}
			req := historyRequest{Profile: "campus", Revision: x.Policy.Revision, Consent: true, Full: true, Filter: historyFilter{Kind: "recharges"}}
			v, e := s.startHistory(x, req, tc.window, false)
			if e != nil {
				t.Fatal(e)
			}
			select {
			case <-g.manual:
			case <-time.After(3 * time.Second):
				t.Fatal("manual did not start")
			}
			grant.Months = map[string]int{"recharges": 3}
			if !tc.auto {
				grant.Action = "storage"
				grant.Auto = false
			}
			if tc.action == "shorten" {
				grant.Months["recharges"] = 12
			}
			x = applyHistoryGrant(t, s, grant, nil)
			if tc.auto {
				s.kickHistory(x.ID)
			}
			switch tc.action {
			case "clear":
				if e := s.changeHistory("clear", "test", x, historyRequest{Revision: x.Policy.Revision, Filter: req.Filter}); e != nil {
					t.Fatal(e)
				}
			case "shorten":
				grant.Months["recharges"] = 3
				applyHistoryGrant(t, s, grant, nil)
			case "cancel":
				if _, e := s.startHistory(x, historyRequest{Action: "cancel", First: v.(historyProgress).ID}, "test", false); e != nil {
					t.Fatal(e)
				}
			}
			close(g.release)
			s.history.wg.Wait()
			if e = s.historyRead(context.Background(), func(tx *sql.Tx) error {
				var got string
				if e := tx.QueryRow("SELECT coalesce(group_concat(num,','),'') FROM (SELECT num FROM vault.records WHERE k='recharges' ORDER BY num)").Scan(&got); e != nil {
					return e
				}
				if got != tc.want {
					t.Fatalf("wrong records %q, want %q", got, tc.want)
				}
				var raw string
				e := tx.QueryRow("SELECT body FROM vault.coverage WHERE a=? AND k='recharges'", x.ID).Scan(&raw)
				if !tc.auto && (tc.window != "test" || tc.action != "") {
					if !errors.Is(e, sql.ErrNoRows) {
						t.Fatal("old or private coverage written to vault", e)
					}
				} else {
					if e != nil {
						return e
					}
					var info coverageInfo
					if e = json.Unmarshal([]byte(raw), &info); e != nil {
						return e
					}
					if info.Updated <= 0 || !info.Complete || info.From < cutoff(3, now) || !tc.auto && info.From != cutoff(3, now) {
						t.Fatal("wrong promoted coverage", info)
					}
				}
				if tc.window != "test" {
					var n int
					if e := tx.QueryRow("SELECT count(*) FROM staged WHERE win='other' AND num IN ('manual','private','expired')").Scan(&n); e != nil {
						return e
					}
					if n != 3 {
						t.Fatal("private window lost history", n)
					}
				}
				return nil
			}); e != nil {
				t.Fatal(e)
			}
		})
	}
}

func TestHistoryDailyClearBoundary(t *testing.T) {
	now := time.Now().In(campusTime)
	p := policy{Months: map[string]int{"daily": 0}, Since: map[string]string{"daily": stamp(now)}}
	for _, offset := range []int{-1, 0, 1} {
		day := localDay(now.AddDate(0, 0, offset))
		r := historyRow{Kind: "daily", Date: day, At: day}
		if stored(p, r, false) != (offset > 0) || !stored(p, r, true) {
			t.Fatal("incorrect daily clear boundary", offset)
		}
	}
}
