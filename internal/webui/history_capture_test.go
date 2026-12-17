package webui

import (
	"database/sql"
	"net/http/httptest"
	"testing"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
)

func TestHistoryManualReadings(t *testing.T) {
	store := newFakeStore()
	d := &sampleDashboard{user: store.cfg.Profiles["campus"].Username}
	g := &sampleSource{ds: d}
	s := testBillServer(t, privateTestDir(t), store, g)
	x := activeHistory(t, s)
	req := historyRequest{Account: x.ID, Revision: x.Policy.Revision, Profile: "campus", Source: "gateway"}
	capture := func() (captureResult, error) {
		return s.captureHistory(httptest.NewRequest("POST", "/", nil), x, req, "test")
	}
	if _, e := capture(); e != errOfflineReading {
		t.Fatal("offline", e)
	}
	g.status = ipgw.Status{Username: "other", Session: ipgw.SessionOnline, ObservedAt: time.Now(), Summary: &ipgw.OnlineSummary{TrafficBytes: 1200}}
	if _, e := capture(); e != errOtherAccount {
		t.Fatal("other account", e)
	}
	g.status.Username = x.User
	g.status.Summary = nil
	if _, e := capture(); e != errNoGatewayReading {
		t.Fatal("online without summary", e)
	}
	g.status.Summary = &ipgw.OnlineSummary{TrafficBytes: 1200}
	a, e := capture()
	if e != nil || a.Saved || a.Reading.Value != 1200 {
		t.Fatal("window", e)
	}
	if err := s.changeHistory("settings", "test", x, historyRequest{Action: "storage", Revision: req.Revision, Months: map[string]int{"snapshots": 12}}); err != nil {
		t.Fatal(err)
	}
	x = activeHistory(t, s)
	if _, e := capture(); e != errHistoryChanged {
		t.Fatal("stale", e)
	}
	req.Revision = x.Policy.Revision
	g.status.ObservedAt = g.status.ObservedAt.Add(time.Second)
	b, e := capture()
	if e != nil || !b.Saved {
		t.Fatal("save", e)
	}
	if e = s.historyTx(false, func(tx *sql.Tx) error {
		v, e := recentPair(tx, x.ID, "test", historyFilter{Kind: "snapshots", Source: "gateway"})
		if e != nil {
			return e
		}
		pair := v.([]historyRow)
		if len(pair) != 2 || pair[0].Key != a.Reading.Key || pair[1].Key != b.Reading.Key {
			t.Fatal("manual readings throttled")
		}
		result, e := compareRows(tx, x.ID, "test", a.Reading.Key, b.Reading.Key)
		if e != nil || result.(ipgw.TrafficDelta).Increase != 0 {
			t.Fatal("equal readings", e)
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	req.Source = "package"
	if _, e = capture(); e != errParams {
		t.Fatal("missing consent", e)
	}
	req.Consent = true
	if r, e := capture(); e != nil || !r.Saved || r.Reading.Source != "package" {
		t.Fatal("package", e)
	}
	d.user = "other"
	if _, e = capture(); e != errOtherAccount {
		t.Fatal("mismatched dashboard", e)
	}
	x.Policy.Archived = true
	if _, e = capture(); e != errHistoryChanged {
		t.Fatal("archive", e)
	}
}

func TestHistoryScheduleAndStorageAreIndependent(t *testing.T) {
	store := newFakeStore()
	d := &sampleDashboard{user: store.cfg.Profiles["campus"].Username, block: make(chan struct{})}
	s := testBillServer(t, privateTestDir(t), store, &sampleSource{ds: d})
	s.history.interval = time.Nanosecond
	x := activeHistory(t, s)
	apply := func(r historyRequest) {
		t.Helper()
		r.Revision = x.Policy.Revision
		if e := s.changeHistory("settings", "test", x, r); e != nil {
			t.Fatal(e)
		}
		s.cancelHistory(x.ID, r.Action == "schedule")
		x = activeHistory(t, s)
	}
	apply(historyRequest{Action: "storage", Months: map[string]int{"usage": 0}})
	on := historyRequest{Action: "schedule", Auto: true, Profile: "campus", Hours: 6, Consent: true}
	apply(on)
	req := historyRequest{Account: x.ID, Revision: x.Policy.Revision, Profile: "campus", Consent: true, Full: true, Filter: historyFilter{Kind: "usage"}}
	if _, e := s.startHistory(x, req, "test", false); e != nil {
		t.Fatal(e)
	}
	apply(historyRequest{Action: "schedule", Hours: 6})
	close(d.block)
	if j := waitHistory(t, s, x); j.State != "done" || j.Count != 28 {
		t.Fatal(j)
	}
	x = activeHistory(t, s)
	if x.Count != 28 || x.Policy.Auto {
		t.Fatal("manual results lost")
	}
	apply(on)
	extra := historyRequest{Action: "storage", Revision: x.Policy.Revision, Months: map[string]int{"usage": 0, "daily": 12}}
	if e := s.changeHistory("settings", "test", x, extra); e != errParams {
		t.Fatal("silent addition", e)
	}
	extra.Consent = true
	apply(extra)
	if !x.Policy.Auto || x.Policy.Profile != "campus" {
		t.Fatal("lost authorization")
	}
	p := store.cfg.Profiles["campus"]
	p.Network.BindIP = "192.0.2.33"
	store.cfg.Profiles["campus"] = p
	s.reconcileHistory()
	x = activeHistory(t, s)
	apply(historyRequest{Action: "storage", Months: map[string]int{"usage": 0, "daily": 6}})
	if x.Policy.Pause == "" {
		t.Fatal("storage change resumed task")
	}
	rev := "manual:" + x.Policy.recordsRevision()
	apply(historyRequest{Action: "storage", Months: map[string]int{}})
	if x.Policy.Auto || x.Count != 0 || x.Policy.accepts(rev) {
		t.Fatal("old task could repopulate deleted records")
	}
}
