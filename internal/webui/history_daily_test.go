package webui

import (
	"database/sql"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
)

func officialChart(t *testing.T, s *Server, account, win, source string) []chartPoint {
	t.Helper()
	var points []chartPoint
	if e := s.historyTx(false, func(tx *sql.Tx) error {
		data, e := statistics(tx, account, win, historyFilter{Kind: "usage", Source: source})
		if e != nil {
			return e
		}
		points = data.(map[string]any)["points"].([]chartPoint)
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	return points
}

func TestHistoryOfficialMerge(t *testing.T) {
	s := testBillServer(t, privateTestDir(t), newFakeStore(), &fakeGateway{})
	x := activeHistory(t, s)
	now := time.Now().In(campusTime)
	start := time.Date(now.Year(), now.Month()-1, 1, 8, 0, 0, 0, campusTime)
	a, b, c := localDay(start), localDay(start.AddDate(0, 0, 1)), localDay(start.AddDate(0, 0, 2))
	rows := historyRows([]ipgw.DailyTraffic{{Date: a, TrafficBytes: 0}})
	for _, day := range []string{a, b} {
		r := historyRow{Kind: "usage", At: day, Date: day, Value: 55}
		r.Key = r.identity()
		rows = append(rows, r)
	}
	for i := 0; i < 3; i++ {
		for _, source := range []string{"package", "gateway"} {
			for j := 0; j < 2; j++ {
				at := start.AddDate(0, 0, i).Add(time.Duration(j) * time.Hour)
				r := historyRow{Kind: "snapshots", Source: source, Date: localDay(at), At: stamp(at), Value: int64(i*100 + j*15), Observed: at.UnixMilli()}
				r.Key = r.identity()
				rows = append(rows, r)
			}
		}
	}
	if e := s.saveRows(x.ID, x.Policy.Revision, "test", rows, false); e != nil {
		t.Fatal(e)
	}
	get := func(source string) []chartPoint { return officialChart(t, s, x.ID, "test", source) }
	if p := get("combined"); len(p) != 3 || p[0].Date != a || p[0].Source != "official" || p[0].Value != 0 || p[1].Date != b || p[1].Source != "usage" || p[1].Value != 55 || p[2].Date != c || p[2].Source != "package" || p[2].Value != 15 {
		t.Fatal(p)
	}
	if p := get("estimates"); len(p) != 3 || p[0].Value != 15 || !p[0].Partial {
		t.Fatal(p)
	}
	if p := get("official"); len(p) != 1 || p[0].Value != 0 {
		t.Fatal(p)
	}
	if p := get("usage"); len(p) != 2 || p[0].Value != 55 {
		t.Fatal(p)
	}
	if len(officialChart(t, s, x.ID, "another", "official")) != 0 {
		t.Fatal("private result leaked across windows")
	}
	if len(officialChart(t, s, "other", "test", "official")) != 0 {
		t.Fatal("private result leaked across accounts")
	}
}

func TestHistoryOfficialSync(t *testing.T) {
	store := newFakeStore()
	now := time.Now().In(campusTime)
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, campusTime)
	prev, today := localDay(first.AddDate(0, 0, -1)), localDay(now)
	d := &sampleDashboard{user: store.cfg.Profiles["campus"].Username, daily: []ipgw.DailyTraffic{{Date: prev, TrafficBytes: 91}, {Date: today, TrafficBytes: 3}}}
	dir := privateTestDir(t)
	s := testBillServer(t, dir, store, &sampleSource{ds: d})
	s.history.interval = time.Nanosecond
	x := activeHistory(t, s)
	req := historyRequest{Account: x.ID, Profile: "campus", Consent: true, Full: true, Revision: x.Policy.Revision}
	syncNow := func(scope string) historyProgress {
		t.Helper()
		req.Filter.Kind = scope
		req.Revision = x.Policy.Revision
		if _, e := s.startHistory(x, req, "test", false); e != nil {
			t.Fatal(e)
		}
		job := waitHistory(t, s, x)
		s.history.wg.Wait()
		return job
	}
	if j := syncNow(""); j.State != "done" || j.Count != 30 || d.dailyCalls != 1 || len(d.pages) != 4 || activeHistory(t, s).Count != 0 {
		t.Fatal(j)
	}
	req.Months = map[string]int{"daily": 12}
	req.Hours = 6
	req.Auto = true
	if e := s.changeHistory("settings", "test", x, req); e != nil {
		t.Fatal(e)
	}
	x = activeHistory(t, s)
	if x.Count != 2 {
		t.Fatal("only daily totals should be saved", x.Count)
	}
	d.daily = []ipgw.DailyTraffic{{Date: today, TrafficBytes: 0}}
	s.scheduleHistory()
	s.history.wg.Wait()
	x = activeHistory(t, s)
	if d.dailyCalls != 2 || len(d.pages) != 4 || x.Count != 2 || officialDue(x.Policy, now) || !officialDue(x.Policy, now.AddDate(0, 0, 1)) {
		t.Fatal("daily scheduling", d.dailyCalls, x.Count)
	}
	other := testBillServer(t, dir, store, &sampleSource{ds: d})
	if p := officialChart(t, other, x.ID, "other", "official"); len(p) != 2 || p[0].Date != prev || p[1].Date != today || p[1].Value != 0 {
		t.Fatal("cold start or correction", p)
	}
	d.dailyErr = errors.New("untrusted statistics failure")
	if j := syncNow("usage"); j.State != "partial" || !j.DailyFailed || j.Count != 28 || j.Message != "官方日统计未更新，已保留本地数据" || len(d.pages) != 8 {
		t.Fatal(j)
	}
	if j := syncNow("bills"); j.State != "done" || d.dailyCalls != 3 {
		t.Fatal(j)
	}
	req.Filter.Kind = "daily"
	req.Action = "archive"
	w := httptest.NewRecorder()
	s.exportHistory(w, x, "test", req)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	report, e := s.readArchive(httptest.NewRequest("POST", "/", nil), x, w.Body.Bytes(), "")
	if e != nil || report.Duplicates != 2 {
		t.Fatal(report, e)
	}
	req.Action = ""
	if e = s.changeHistory("clear", "test", x, req); e != nil {
		t.Fatal(e)
	}
	if e = s.saveRows(x.ID, x.Policy.Revision, "test", historyRows(d.daily), true); e != errHistoryChanged {
		t.Fatal("stale write", e)
	}
	x = activeHistory(t, s)
	d.dailyErr = nil
	req.Full = false
	if j := syncNow("daily"); j.State != "done" || activeHistory(t, s).Count != 0 {
		t.Fatal("cleared days came back", j)
	}
	req.Full = true
	if j := syncNow("daily"); j.State != "done" || activeHistory(t, s).Count != 1 || len(d.pages) != 8 {
		t.Fatal("manual full", j)
	}
	req.Auto = false
	req.Months = map[string]int{}
	if e = s.changeHistory("settings", "test", x, req); e != nil || activeHistory(t, s).Count != 0 {
		t.Fatal("disable", e)
	}
}

func TestHistoryDailyRequiresOptIn(t *testing.T) {
	store := newFakeStore()
	d := &sampleDashboard{user: store.cfg.Profiles["campus"].Username}
	s := testBillServer(t, privateTestDir(t), store, &sampleSource{ds: d})
	s.history.interval = time.Nanosecond
	x := activeHistory(t, s)
	req := historyRequest{Revision: x.Policy.Revision, Months: map[string]int{"usage": 0}, Hours: 6, Auto: true, Profile: "campus", Consent: true}
	if e := s.changeHistory("settings", "test", x, req); e != nil {
		t.Fatal(e)
	}
	s.scheduleHistory()
	s.history.wg.Wait()
	if d.dailyCalls != 0 || len(d.pages) == 0 {
		t.Fatal("existing permission changed")
	}
	x = activeHistory(t, s)
	req.Revision = x.Policy.Revision
	req.Months["daily"] = 12
	if e := s.changeHistory("settings", "test", x, req); e != nil {
		t.Fatal(e)
	}
	s.scheduleHistory()
	s.history.wg.Wait()
	if d.dailyCalls != 1 {
		t.Fatal("new permission delayed", d.dailyCalls)
	}
}

func TestHistoryAutoOfficialCheckpoints(t *testing.T) {
	store := newFakeStore()
	d := &sampleDashboard{user: store.cfg.Profiles["campus"].Username}
	s := testBillServer(t, privateTestDir(t), store, &sampleSource{ds: d})
	s.history.interval = time.Nanosecond
	x := activeHistory(t, s)
	req := historyRequest{Revision: x.Policy.Revision, Months: map[string]int{"bills": 12}, Hours: 6, Auto: true, Profile: "campus", Consent: true}
	if e := s.changeHistory("settings", "test", x, req); e != nil {
		t.Fatal(e)
	}
	run := func() historyProgress {
		s.scheduleHistory()
		s.history.wg.Wait()
		x = activeHistory(t, s)
		return s.historyJobs("test")[x.ID]
	}
	if j := run(); j.State != "done" || d.billCalls != 1 || d.dailyCalls != 0 {
		t.Fatal(j)
	}
	req.Months["daily"] = 12
	req.Revision = x.Policy.Revision
	if e := s.changeHistory("settings", "test", x, req); e != nil {
		t.Fatal(e)
	}
	d.dailyErr = errors.New("untrusted content")
	if j := run(); j.State != "partial" || x.Policy.Pause != "" || d.billCalls != 1 || d.dailyCalls != 1 || x.Policy.OfficialAt != 0 {
		t.Fatal(j)
	}
	forceDue := func(rollover bool) {
		t.Helper()
		if e := s.historyTx(false, func(tx *sql.Tx) error {
			p, e := getPolicy(tx, x.ID)
			if e != nil {
				return e
			}
			p.Next = 0
			if rollover {
				yesterday := time.Now().In(campusTime).AddDate(0, 0, -1).Unix()
				p.OfficialAt = yesterday
				p.Daily = yesterday
			}
			return savePolicy(tx, x.ID, p)
		}); e != nil {
			t.Fatal(e)
		}
	}
	d.dailyErr = nil
	d.daily = []ipgw.DailyTraffic{{Date: localDay(time.Now()), TrafficBytes: 1}}
	forceDue(false)
	j := run()
	if j.State != "done" || x.Count != 1 || d.billCalls != 1 || d.dailyCalls != 2 {
		t.Fatal("retry should fetch only official data", j)
	}
	forceDue(false)
	if next := run(); next.ID != j.ID || d.billCalls != 1 || d.dailyCalls != 2 {
		t.Fatal("already checked today", next)
	}
	forceDue(true)
	if next := run(); next.State != "done" || d.billCalls != 2 || d.dailyCalls != 3 || x.Count != 1 {
		t.Fatal("calendar day changed", next)
	}
}

func TestHistoryDailyRetentionAndValidation(t *testing.T) {
	s := testBillServer(t, privateTestDir(t), newFakeStore(), &fakeGateway{})
	x := activeHistory(t, s)
	now := time.Now().In(campusTime)
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, campusTime)
	data := []ipgw.DailyTraffic{}
	for _, delta := range []int{-12, -11, -3, -2, 0} {
		data = append(data, ipgw.DailyTraffic{Date: localDay(month.AddDate(0, delta, 0)), TrafficBytes: 1})
	}
	rows := historyRows(data)
	if e := s.saveRows(x.ID, x.Policy.Revision, "test", rows, false); e != nil {
		t.Fatal(e)
	}
	for _, n := range []int{12, 3} {
		req := historyRequest{Revision: x.Policy.Revision, Months: map[string]int{"daily": n}, Hours: 6}
		if e := s.changeHistory("settings", "test", x, req); e != nil {
			t.Fatal(e)
		}
		x = activeHistory(t, s)
		want := map[int]int{12: 4, 3: 2}[n]
		got := officialChart(t, s, x.ID, "test", "official")
		if x.Count != want || len(got) != want || got[0].Date != cutoff(n, now) {
			t.Fatal(n, x.Count, got)
		}
	}
	bad := rows[0]
	bad.IP = "192.0.2.1"
	if validTransferFields(bad) {
		t.Fatal("unexpected session data on daily import")
	}
	bad = rows[0]
	bad.Value = -1
	if bad.validate() {
		t.Fatal("negative total")
	}
	bad = historyRows([]ipgw.DailyTraffic{{Date: localDay(now.AddDate(0, 0, 1))}})[0]
	if bad.validate() {
		t.Fatal("future date")
	}
}
