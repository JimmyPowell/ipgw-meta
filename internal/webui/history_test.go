package webui

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/netip"
	"os"
	"testing"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

type sampleSource struct {
	fakeGateway
	ds *sampleDashboard
}

func (g *sampleSource) OpenDashboard(ctx context.Context, opts app.DashboardOptions) (app.DashboardSession, error) {
	return g.ds, nil
}

type sampleDashboard struct {
	longHistory bool
	app.DashboardSession
	user       string
	daily      []ipgw.DailyTraffic
	dailyErr   error
	dailyCalls int
	billCalls  int
	pages      []int
	block      chan struct{}
}

func (d *sampleDashboard) AccountSummary(context.Context) (ipgw.AccountSummary, error) {
	return ipgw.AccountSummary{Identity: ipgw.AccountIdentity{Username: d.user}, ObservedAt: time.Now()}, nil
}
func (d *sampleDashboard) ListDailyTraffic(context.Context) ([]ipgw.DailyTraffic, error) {
	d.dailyCalls++
	return d.daily, d.dailyErr
}
func (d *sampleDashboard) ListBills(context.Context, ipgw.PageRequest) ([]ipgw.BillRecord, error) {
	d.billCalls++
	return nil, nil
}
func (d *sampleDashboard) ListRecharges(context.Context, ipgw.PageRequest) ([]ipgw.RechargeRecord, error) {
	return nil, nil
}
func (d *sampleDashboard) Close() error { return nil }
func (d *sampleDashboard) ListUsageHistory(ctx context.Context, p ipgw.PageRequest) ([]ipgw.UsageRecord, error) {
	if d.block != nil {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-d.block:
		}
	}
	d.pages = append(d.pages, p.Page)
	n := min(p.Page, 3)
	if d.longHistory {
		n = min(p.Page, 7)
	}
	var data []ipgw.UsageRecord
	for i := 0; i < 10; i++ {
		end := time.Date(2026, 11, 12, 0, 0, 0, 0, campusTime).Add(-time.Minute * time.Duration(n*9+i))
		data = append(data, ipgw.UsageRecord{StartedAt: end.Add(-time.Hour), EndedAt: end, IP: netip.MustParseAddr("192.0.2.1"), TrafficBytes: 100})
	}
	return data, nil
}
func activeHistory(t *testing.T, s *Server) historyAccount {
	t.Helper()
	list, e := s.historyAccounts("test")
	if e != nil {
		t.Fatal(e)
	}
	for _, x := range list {
		return x
	}
	t.Fatal("missing account")
	return historyAccount{}
}
func waitHistory(t *testing.T, s *Server, x historyAccount) historyProgress {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		job := s.historyJobs("test")[x.ID]
		if job.State != "running" {
			return job
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("sync timeout")
	return historyProgress{}
}
func TestHistorySyncAndTransfer(t *testing.T) {
	store := newFakeStore()
	d := &sampleDashboard{user: store.cfg.Profiles["campus"].Username}
	dir := privateTestDir(t)
	s := testBillServer(t, dir, store, &sampleSource{ds: d})
	s.history.interval = time.Nanosecond
	x := activeHistory(t, s)
	if _, err := os.Stat(s.historyPath()); !os.IsNotExist(err) {
		t.Fatal("opt-in required")
	}
	req := historyRequest{Account: x.ID, Revision: x.Policy.Revision, Profile: "campus", Consent: true, Full: true, Filter: historyFilter{Kind: "usage"}}
	if _, e := s.startHistory(x, req, "test", false); e != nil {
		t.Fatal(e)
	}
	if j := waitHistory(t, s, x); j.State != "done" || j.Count != 28 || len(d.pages) != 4 {
		t.Fatal(j, d.pages)
	}
	if _, err := os.Stat(s.historyPath()); !os.IsNotExist(err) {
		t.Fatal("temporary query wrote history")
	}
	if err := s.historyTx(false, func(tx *sql.Tx) error {
		for win, want := range map[string]int{"test": 28, "another": 0} {
			result, e := listRecords(tx, x.ID, win, req.Filter)
			if e != nil {
				return e
			}
			if result.(map[string]any)["total"] != want {
				t.Fatal("window isolation")
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	req.Months = map[string]int{"usage": 0, "snapshots": 0}
	req.Hours = 6
	req.Auto = true
	if e := s.changeHistory("settings", "test", x, req); e != nil {
		t.Fatal(e)
	}
	x = activeHistory(t, s)
	req.Revision = x.Policy.Revision
	if x.Count != 29 || x.Policy.Binding == "" || x.Recent == nil {
		t.Fatal(x.Count)
	}
	if _, e := s.startHistory(x, req, "test", false); e != nil {
		t.Fatal(e)
	}
	if j := waitHistory(t, s, x); j.State != "done" || activeHistory(t, s).Count != 30 {
		t.Fatal(j)
	}
	w := httptest.NewRecorder()
	req.Action = "archive"
	s.exportHistory(w, x, "test", req)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	httpReq := httptest.NewRequest("POST", "/", nil)
	data := w.Body.Bytes()
	report, e := s.readArchive(httpReq, x, data, "")
	if e != nil || report.Duplicates != 28 {
		t.Fatal(report, e)
	}
	if e := s.changeHistory("clear", "test", x, req); e != nil {
		t.Fatal(e)
	}
	if e = s.saveRows(x.ID, req.Revision, "test", []historyRow{*x.Recent}, true); e != errHistoryChanged {
		t.Fatal(e)
	}
	x = activeHistory(t, s)
	if x.Count != 2 {
		t.Fatal(x.Count)
	}
	report, e = s.readArchive(httpReq, x, data, "")
	if e != nil || report.Added != 28 || activeHistory(t, s).Count != 2 {
		t.Fatal(report, e)
	}
	if _, e = s.readArchive(httpReq, x, data, "invalid"); e == nil {
		t.Fatal("bad digest accepted")
	}
	if _, e = s.readArchive(httpReq, x, data, report.Digest); e != nil || activeHistory(t, s).Count != 30 {
		t.Fatal(e)
	}
	other := testBillServer(t, dir, store, &sampleSource{ds: d})
	y := activeHistory(t, other)
	if y.Count != 30 {
		t.Fatal("restart")
	}
	req.Action = ""
	req.Revision = y.Policy.Revision
	d.block = make(chan struct{})
	if _, e = s.startHistory(x, req, "test", false); e != nil {
		t.Fatal(e)
	}
	if _, e = other.startHistory(y, req, "test", false); e != errInProgress {
		t.Fatal(e)
	}
	s.stopHistory(x.ID)
	s.history.wg.Wait()
	delete(store.cfg.Profiles, "campus")
	s.reconcileHistory()
	y = activeHistory(t, other)
	if !y.Policy.Archived || y.Policy.Auto {
		t.Fatal("archive")
	}
}
func TestHistoryEndpoints(t *testing.T) {
	s := testBillServer(t, privateTestDir(t), newFakeStore(), &fakeGateway{})
	x := activeHistory(t, s)
	for _, c := range []struct {
		op, method string
		code       int
	}{{"accounts", "GET", 200}, {"records", "POST", 200}, {"statistics", "POST", 200}, {"sync", "GET", 200}, {"settings", "POST", 400}, {"clear", "POST", 400}} {
		body, _ := json.Marshal(historyRequest{Account: x.ID, Filter: historyFilter{Kind: "usage"}})
		r := httptest.NewRequest(c.method, historyPrefix+c.op, bytes.NewReader(body))
		r.Header.Set("X-History-Window", "test-local-window-01")
		r.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, r)
		if rec.Code != c.code {
			t.Fatal(c, rec.Code, rec.Body.String())
		}
	}
}
func TestHistoryStatistics(t *testing.T) {
	s := testBillServer(t, privateTestDir(t), newFakeStore(), &fakeGateway{})
	x := activeHistory(t, s)
	var samples []historyRow
	for i, v := range []int64{10, 25, 1, 4, 30} {
		at := time.Date(2026, 2, 1, 2+i, 0, 0, 0, campusTime)
		r := historyRow{Kind: "snapshots", Date: localDay(at), At: stamp(at), Source: "package", Value: v, Observed: at.UnixMilli()}
		r.Key = r.identity()
		samples = append(samples, r)
	}
	if e := s.saveRows(x.ID, x.Policy.Revision, "test", samples, false); e != nil {
		t.Fatal(e)
	}
	e := s.historyTx(false, func(tx *sql.Tx) error {
		if _, e := compareRows(tx, x.ID, "test", samples[0].Key, samples[4].Key); e == nil {
			t.Fatal("reset ignored")
		}
		if _, e := compareRows(tx, x.ID, "test", samples[0].Key, samples[1].Key); e != nil {
			return e
		}
		data, e := statistics(tx, x.ID, "test", historyFilter{Kind: "usage", Source: "estimates"})
		if e != nil {
			return e
		}
		points := data.(map[string]any)["points"].([]chartPoint)
		if len(points) != 1 || points[0].Value != 44 || !points[0].Partial {
			t.Fatal(points)
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
}
func BenchmarkHistoryPages(b *testing.B) {
	for _, n := range []int{1000, 10000, 100000, 500000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			s, e := NewServer(Options{ConfigBaseDir: privateTestDir(b), Gateway: &fakeGateway{}, Store: newFakeStore()})
			if e != nil {
				b.Fatal(e)
			}
			e = s.historyTx(true, func(tx *sql.Tx) error {
				_, e := tx.Exec(`WITH RECURSIVE samples(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM samples WHERE i<?) INSERT INTO vault.records SELECT 'a','usage',printf('%064x',i),date('2026-01-01','+'||(i%365)||' day'),printf('%010d',i),i,'','','',json_object('kind','usage','value',i) FROM samples`, n)
				return e
			})
			if e != nil {
				b.Fatal(e)
			}
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if e = s.historyTx(false, func(tx *sql.Tx) error {
					_, e := listRecords(tx, "a", "", historyFilter{Kind: "usage", Size: 50, Page: 5})
					if e != nil {
						return e
					}
					_, e = statistics(tx, "a", "", historyFilter{Kind: "usage"})
					return e
				}); e != nil {
					b.Fatal(e)
				}
			}
		})
	}
}

func TestHistoryReleaseAndRecovery(t *testing.T) {
	dir := privateTestDir(t)
	s := testBillServer(t, dir, newFakeStore(), &fakeGateway{})
	x := activeHistory(t, s)
	at := time.Now()
	r := historyRow{Kind: "snapshots", Source: "package", Date: localDay(at), At: stamp(at), Observed: at.UnixMilli()}
	r.Key = r.identity()
	if err := s.saveRows(x.ID, x.Policy.Revision, "test", []historyRow{r}, false); err != nil {
		t.Fatal(err)
	}
	if activeHistory(t, s).Recent == nil {
		t.Fatal("missing temporary reading")
	}
	s.releaseWindow("test")
	if e := s.saveRows(x.ID, x.Policy.Revision, "test", []historyRow{r}, false); e != nil {
		t.Fatal(e)
	}
	if activeHistory(t, s).Recent != nil {
		t.Fatal("released window revived")
	}
	if e := privatePath(s.historyPath(), true); e != nil {
		t.Fatal(e)
	}
	damaged := bytes.Repeat([]byte("x"), 512)
	if e := os.WriteFile(s.historyPath(), damaged, 0600); e != nil {
		t.Fatal(e)
	}
	req := httptest.NewRequest("GET", historyPrefix+"accounts", nil)
	req.Header.Set("X-History-Window", "new-window-for-recovery")
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)
	if w.Code != 200 || !s.archive.temporary.Load() {
		t.Fatal(w.Code)
	}
	if e := s.saveRows(x.ID, x.Policy.Revision, "other", []historyRow{r}, false); e != nil {
		t.Fatal(e)
	}
	list, e := s.historyAccounts("other")
	if e != nil || list[x.ID].Recent == nil {
		t.Fatal("temporary fallback failed", e)
	}
	got, e := os.ReadFile(s.historyPath())
	if e != nil || !bytes.Equal(got, damaged) {
		t.Fatal("damaged history overwritten")
	}
}
func TestHistoryAutomationConsentAndBinding(t *testing.T) {
	store := newFakeStore()
	s := testBillServer(t, privateTestDir(t), store, &sampleSource{ds: &sampleDashboard{user: store.cfg.Profiles["campus"].Username}})
	x := activeHistory(t, s)
	req := historyRequest{Revision: x.Policy.Revision, Profile: "campus", Auto: true, Hours: 6, Months: map[string]int{"snapshots": 24}}
	if e := s.changeHistory("settings", "test", x, req); e != errParams {
		t.Fatal("consent required", e)
	}
	req.Consent = true
	if e := s.changeHistory("settings", "test", x, req); e != nil {
		t.Fatal(e)
	}
	s.scheduleHistory()
	if result := waitHistory(t, s, x); result.State != "done" {
		t.Fatal(result)
	}
	x = activeHistory(t, s)
	if x.Count != 1 || x.Policy.Next <= time.Now().Unix() {
		t.Fatal("automatic snapshot not scheduled")
	}
	p := store.cfg.Profiles["campus"]
	p.Network.BindIP = "192.0.2.33"
	store.cfg.Profiles["campus"] = p
	s.reconcileHistory()
	y := activeHistory(t, s)
	if y.Policy.Pause == "" || y.Policy.Revision == x.Policy.Revision {
		t.Fatal("source change ignored")
	}
}

func TestHistoryLegacyMigrationDoesNotGrantFullConsent(t *testing.T) {
	s := testBillServer(t, privateTestDir(t), newFakeStore(), &fakeGateway{})
	scope, e := s.billScope("campus")
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now().In(campusTime)
	date := now.Format("2006-01-02 15:04")
	key := digest(scope.key, "bill-42", date)
	old := trendFile{Version: 1, Profiles: map[string]billHistory{scope.key: {
		Enabled: true, Months: 12, Revision: "v1", Points: []billPoint{{Date: date, Key: key, Bytes: 1200, Queried: now}},
	}}}
	if e = config.UpdatePrivateCache(s.legacyPath(), func([]byte) ([]byte, error) { return json.Marshal(old) }); e != nil {
		t.Fatal(e)
	}
	x := activeHistory(t, s)
	if x.Reduced != 1 || len(x.Policy.Months) != 0 || x.Policy.Auto {
		t.Fatal("migration changed consent")
	}
	if _, e = os.Stat(s.legacyPath()); !os.IsNotExist(e) {
		t.Fatal("old copy retained")
	}
	records := historyRows([]ipgw.BillRecord{{ID: "bill-42", Date: date, TrafficBytes: 1400}})
	if e = s.saveRows(x.ID, x.Policy.Revision, "test", records, false); e != nil {
		t.Fatal(e)
	}
	if e = s.historyTx(false, func(tx *sql.Tx) error {
		stat, e := statistics(tx, x.ID, "test", historyFilter{Kind: "bills"})
		if e != nil {
			return e
		}
		points := stat.(map[string]any)["points"].([]chartPoint)
		if len(points) != 1 || points[0].Value != 1400 {
			t.Fatal("duplicate legacy reading")
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
}
func TestHistoryAggregatePrecedenceAndRetention(t *testing.T) {
	s := testBillServer(t, privateTestDir(t), newFakeStore(), &fakeGateway{})
	x := activeHistory(t, s)
	before := time.Now().In(campusTime)
	at := time.Date(before.Year(), before.Month(), 1, 0, 0, 0, 0, campusTime)
	req := historyRequest{Revision: x.Policy.Revision, Hours: 6, Months: map[string]int{"usage": 3, "recharges": 3, "snapshots": 3}}
	if e := s.changeHistory("settings", "test", x, req); e != nil {
		t.Fatal(e)
	}
	x = activeHistory(t, s)
	data := historyRows([]ipgw.UsageRecord{
		{IP: netip.MustParseAddr("192.0.2.2"), StartedAt: at.Add(-time.Minute), EndedAt: at, TrafficBytes: 9},
		{IP: netip.MustParseAddr("192.0.2.2"), StartedAt: at.AddDate(0, -4, 0), EndedAt: at.AddDate(0, -4, 0), TrafficBytes: 7},
	})
	for i, source := range []string{"gateway", "package"} {
		for j := 0; j < 2; j++ {
			ts := at.Add(time.Hour * time.Duration(j))
			r := historyRow{Kind: "snapshots", At: stamp(ts), Date: localDay(ts), Source: source, Value: int64((i + 1) * j), Observed: ts.UnixMilli()}
			r.Key = r.identity()
			data = append(data, r)
		}
	}
	for i, n := range []int64{-400, 0, 400} {
		data = append(data, historyRows([]ipgw.RechargeRecord{{ID: fmt.Sprint(i), PaidAt: at, Amount: &ipgw.Money{Currency: "CNY", MinorUnits: n}}})...)
	}
	if e := s.saveRows(x.ID, x.Policy.Revision, "test", data, true); e != nil {
		t.Fatal(e)
	}
	if activeHistory(t, s).Count != 8 {
		t.Fatal("retention error")
	}
	err := s.historyTx(false, func(tx *sql.Tx) error {
		for source, want := range map[string]int64{"combined": 9, "estimates": 2, "gateway": 1, "money": 0} {
			filter := historyFilter{Kind: "usage", Source: source}
			if source == "money" {
				filter.Kind = "recharges"
			}
			stats, e := statistics(tx, x.ID, "test", filter)
			if e != nil {
				return e
			}
			points := stats.(map[string]any)["points"].([]chartPoint)
			if len(points) != 1 || points[0].Value != want || source == "money" && points[0].Count != 3 {
				t.Fatal(source, points)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSnapshotAliasRoundTrip(t *testing.T) {
	s := testBillServer(t, privateTestDir(t), newFakeStore(), &fakeGateway{})
	x := activeHistory(t, s)
	at := time.Now()
	r := historyRow{Kind: "snapshots", Source: "package", Observed: at.UnixMilli(), Date: localDay(at), At: stamp(at), Value: 12340000000, Unit: "G"}
	r.Key = r.identity()
	req := historyRequest{Account: x.ID, Revision: x.Policy.Revision, Months: map[string]int{"snapshots": 12}, Hours: 6}
	if e := s.changeHistory("settings", "a", x, req); e != nil {
		t.Fatal(e)
	}
	x = activeHistory(t, s)
	if err := s.saveRows(x.ID, x.Policy.Revision, "a", []historyRow{r}, true); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	s.exportHistory(w, x, "a", historyRequest{Action: "archive"})
	rep, err := s.readArchive(httptest.NewRequest("POST", "/", nil), x, w.Body.Bytes(), "")
	if err != nil || rep.Duplicates != 1 || rep.Conflicts != 0 {
		t.Fatal(rep, err)
	}
	for _, unit := range []string{"G", "k", "M", "t", "byte", "BYTES", "GiB", ""} {
		r.Unit = unit
		if !validTransferFields(r) {
			t.Fatal(unit)
		}
	}
	r.Unit = "bogus"
	if validTransferFields(r) {
		t.Fatal("unknown unit accepted")
	}
}

func TestTwoWindowPackageArchives(t *testing.T) {
	s := testBillServer(t, privateTestDir(t), newFakeStore(), &fakeGateway{})
	defer s.closeHistory()
	x := activeHistory(t, s)
	at := time.Now().Add(-time.Minute)
	var archives [][]byte
	for _, win := range []string{"one", "two"} {
		r := historyRow{Kind: "snapshots", Source: "package", Observed: at.UnixMilli(), Date: localDay(at), At: stamp(at), Value: 12340000000, Unit: "G"}
		r.Key = r.identity()
		if err := s.saveRows(x.ID, x.Policy.Revision, win, []historyRow{r}, false); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		s.exportHistory(w, x, win, historyRequest{Action: "archive"})
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
		archives = append(archives, w.Body.Bytes())
		at = at.Add(time.Second)
	}
	req := historyRequest{Account: x.ID, Revision: x.Policy.Revision, Months: map[string]int{"snapshots": 12}, Hours: 6, Action: "storage"}
	if err := s.changeHistory("settings", "one", x, req); err != nil {
		t.Fatal(err)
	}
	x = activeHistory(t, s)
	for i, b := range archives {
		h := httptest.NewRequest("POST", "/", nil)
		rep, err := s.readArchive(h, x, b, "")
		if err != nil || rep.Duplicates != 1-i || rep.Added != i {
			t.Fatal(i, rep, err)
		}
		if _, e := s.readArchive(h, x, b, rep.Digest); e != nil {
			t.Fatal(e)
		}
	}
	if n := activeHistory(t, s).Count; n != 2 {
		t.Fatal(n)
	}
}

func TestSingleUseHistoryBackfill(t *testing.T) {
	for _, mode := range []string{"incremental", "backfill", "restart", "revoked"} {
		t.Run(mode, func(t *testing.T) {
			s, _, g, req := historyDesktopFixture(t)
			g.d.longHistory = true
			req.BackfillOnce = true
			applyHistoryGrant(t, s, req, errParams)
			req.Months = map[string]int{"usage": 0}
			req.BackfillOnce = mode != "incremental"
			x := applyHistoryGrant(t, s, req, nil)
			req.BackfillOnce = true
			applyHistoryGrant(t, s, req, errParams)
			if mode == "restart" {
				s.history.backfills = nil
			}
			if mode == "revoked" {
				applyHistoryGrant(t, s, historyRequest{Action: "schedule", Hours: 6}, nil)
				req.BackfillOnce = false
				x = applyHistoryGrant(t, s, req, nil)
			}
			s.kickHistory(x.ID)
			job := waitHistory(t, s, x)
			want := 5
			if mode == "backfill" {
				want = 8
			}
			if job.State != "done" || job.Full || job.Backfill != (mode == "backfill") || len(g.d.pages) != want || len(s.history.backfills) > 0 {
				t.Fatalf("state=%s pages=%v backfill=%v", job.State, g.d.pages, job.Backfill)
			}
			latest := activeHistory(t, s)
			if (latest.Policy.Backfill != "") != (mode == "restart") {
				t.Fatalf("unexpected status: %q", latest.Policy.Backfill)
			}
			if e := s.historyRead(context.Background(), func(tx *sql.Tx) error {
				out, e := listRecords(tx, x.ID, "test", historyFilter{Kind: "usage"})
				if e != nil {
					return e
				}
				c, ok := out.(map[string]any)["coverage"].(*coverageInfo)
				if !ok || c.Complete != (mode == "backfill") || c.Page != want {
					t.Errorf("list coverage: %+v", c)
				}
				return nil
			}); e != nil {
				t.Fatal(e)
			}
		})
	}
}

// The UI now uses the history service for both series. Keep identity and
// adjacent-page overlap coverage here, next to the authoritative aggregation.
func TestHistorySeriesIdentity(t *testing.T) {
	bills := historyRows([]ipgw.BillRecord{
		{ID: "a", Date: "2026-01-01 00:05", TrafficBytes: 10},
		{ID: "b", Date: "2026-01-01 00:05", TrafficBytes: 10},
		{ID: "a", Date: "2026-01-01 00:05", TrafficBytes: 20},
		{ID: "a", Date: "2026-02-01 00:05", TrafficBytes: 10},
	})
	if bills[0].Key == bills[1].Key || bills[0].Key != bills[2].Key || bills[0].Key == bills[3].Key {
		t.Fatal("only corrections to the same bill at the same time should merge")
	}
	a := historyRow{Kind: "usage", Value: 1}
	b := historyRow{Kind: "usage", Value: 2}
	a.Key, b.Key = a.identity(), b.identity()
	var seq usageSequence
	first := seq.merge([]historyRow{a, a, b})
	next := seq.merge([]historyRow{a, b, a})
	if len(first) != 3 || first[0].Key == first[1].Key || len(next) != 1 || next[0].Occurrence != 2 {
		t.Fatal("remove overlapping prefixes while retaining repeated usage within pages")
	}
	if len(seq.merge([]historyRow{a, b, a})) != 0 {
		t.Fatal("a repeated page should not increase usage")
	}
}
