package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

const testHistoryRoute = "/api/v1/account/bills/history?profile=campus"

type billGateway struct {
	fakeGateway
	list func() []ipgw.BillRecord
}

type billSession struct {
	app.DashboardSession
	list func() []ipgw.BillRecord
}

func (g *billGateway) OpenDashboard(_ context.Context, _ app.DashboardOptions) (app.DashboardSession, error) {
	return &billSession{list: g.list}, nil
}
func (s *billSession) Close() error { return nil }
func (s *billSession) ListBills(context.Context, ipgw.PageRequest) ([]ipgw.BillRecord, error) {
	return s.list(), nil
}

func testBillServer(t *testing.T, dir string, store *fakeStore, g Gateway) *Server {
	t.Helper()
	s, err := NewServer(Options{ConfigBaseDir: dir, Gateway: g, Store: store})
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func trendRequest(s *Server, method, url string, data any) *httptest.ResponseRecorder {
	payload, _ := json.Marshal(data)
	req := httptest.NewRequest(method, url, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec
}
func historyResponse(t *testing.T, rec *httptest.ResponseRecorder) billHistory {
	t.Helper()
	var res struct {
		Data billHistory `json:"data"`
	}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &res) != nil {
		t.Fatal("unexpected history response", rec.Code, rec.Body.String())
	}
	return res.Data
}

func TestBillHistoryMinutePrecisionPage(t *testing.T) {
	// The portal can return a whole page of timestamps without seconds.
	records := make([]ipgw.BillRecord, 10)
	for i := range records {
		date := time.Date(2025, time.December-time.Month(i), 1, 0, 5+i, 0, 0, time.UTC)
		records[i] = ipgw.BillRecord{ID: date.Format("200601"), Date: date.Format("2006-01-02 15:04"), TrafficBytes: int64(i) * 1_000_000_000}
	}
	g := &billGateway{list: func() []ipgw.BillRecord { return records }}
	s := testBillServer(t, privateTestDir(t), newFakeStore(), g)
	batch := historyResponse(t, trendRequest(s, "GET", "/api/v1/account/bills?profile=campus", nil))
	if len(batch.Points) != len(records) {
		t.Fatalf("got %d trend points for %d minute-precision bills", len(batch.Points), len(records))
	}
	for i, p := range batch.Points {
		if p.Date != records[i].Date || p.Bytes != records[i].TrafficBytes {
			t.Fatalf("unexpected date or traffic at index %d", i)
		}
	}
	for _, date := range []string{"2025-02-29 00:05", "2025-01-01 00:60", "2025-01-01 00:05unknown"} {
		if _, ok := billMonth(date); ok {
			t.Errorf("accepted invalid bill date %q", date)
		}
	}
}

func TestBillHistoryOptInAndErasure(t *testing.T) {
	dir := privateTestDir(t)
	store := newFakeStore()
	date := time.Now().In(campusTime).Format("2006-01-02 15:04")
	const rawID = "BILL-PRIVATE-IDENTIFIER"
	g := &billGateway{list: func() []ipgw.BillRecord {
		return []ipgw.BillRecord{
			{ID: rawID, Date: date, TrafficBytes: 18500000000, DurationSeconds: 87654},
			{ID: "second", Date: date, TrafficBytes: 80},
			{ID: "unknown", Date: "unrecognized", TrafficBytes: 90},
		}
	}}
	s := testBillServer(t, dir, store, g)
	get := func(s *Server) billHistory { return historyResponse(t, trendRequest(s, "GET", testHistoryRoute, nil)) }
	initial := get(s)
	if initial.Enabled || initial.Months != 12 {
		t.Fatal(initial)
	}
	batch := historyResponse(t, trendRequest(s, "GET", "/api/v1/account/bills?profile=campus", nil))
	if len(batch.Points) != 2 || batch.Points[0].Proof == "" {
		t.Fatal("expected two verified observations")
	}
	if _, err := os.Stat(s.historyPath()); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unexpected persistence")
	}
	put := func(enabled bool, months int, rev string, points []billPoint) *httptest.ResponseRecorder {
		return trendRequest(s, "PUT", testHistoryRoute, map[string]any{"enabled": enabled, "months": months, "revision": rev, "include": points})
	}
	if rec := put(true, 13, initial.Revision, nil); rec.Code != 400 {
		t.Fatal("invalid months accepted")
	}
	saved := historyResponse(t, put(true, 12, initial.Revision, batch.Points))
	if !saved.Enabled || len(saved.Points) != 2 || saved.Points[0].Proof != "" {
		t.Fatal("missing saved points")
	}
	reader := testBillServer(t, dir, store, &fakeGateway{})
	if len(get(reader).Points) != 2 {
		t.Fatal("restart lost points")
	}
	if rec := trendRequest(s, "GET", "/api/v1/account/bills", nil); rec.Code != 200 {
		t.Fatal(rec.Code)
	}
	if len(get(reader).Points) != 2 {
		t.Fatal("duplicate points")
	}
	raw, err := os.ReadFile(s.historyPath())
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{rawID, "duration", "cost", "proof", "20260001", "campus"} {
		if bytes.Contains(raw, []byte(private)) {
			t.Fatal("unexpected private field")
		}
	}
	for _, url := range []string{"/api/v1/system/backup", "/api/v1/system/diagnostics", "/api/v1/activities"} {
		rec := trendRequest(s, "GET", url, nil)
		if rec.Code != 200 || strings.Contains(rec.Body.String(), saved.Points[0].Key) || strings.Contains(rec.Body.String(), "18500000000") {
			t.Fatal("history export", url, rec.Code)
		}
	}
	cleared := historyResponse(t, trendRequest(reader, "DELETE", testHistoryRoute+"&revision="+saved.Revision, nil))
	if len(cleared.Points) != 0 || !cleared.Enabled || cleared.Revision == saved.Revision {
		t.Fatal("failed clear")
	}
	if rec := put(true, 12, saved.Revision, batch.Points); rec.Code != 409 {
		t.Fatal("stale write accepted")
	}
	if rec := put(true, 12, cleared.Revision, batch.Points); rec.Code != 409 {
		t.Fatal("stale points accepted")
	}
	if _, err := os.Stat(s.historyPath() + ".lkg"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("left a history copy")
	}
	historyResponse(t, trendRequest(s, "GET", "/api/v1/account/bills", nil))
	if len(get(reader).Points) != 2 {
		t.Fatal("implicit save failed")
	}
	historyResponse(t, put(false, 3, cleared.Revision, nil))
	if len(get(reader).Points) != 0 || get(reader).Enabled {
		t.Fatal("disable retained points")
	}
}

func TestBillHistoryClearWhileLoading(t *testing.T) {
	dir := privateTestDir(t)
	store := newFakeStore()
	started, finish := make(chan struct{}), make(chan struct{})
	g := &billGateway{list: func() []ipgw.BillRecord {
		close(started)
		<-finish
		return []ipgw.BillRecord{{ID: "one", Date: time.Now().In(campusTime).Format("2006-01"), TrafficBytes: 12}}
	}}
	s := testBillServer(t, dir, store, g)
	reader := testBillServer(t, dir, store, &fakeGateway{})
	scope, _ := s.billScope("campus")
	_, err := s.updateHistory(scope, func(h *billHistory) error { h.Enabled = true; h.Revision = "enabled"; return nil })
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- trendRequest(s, "GET", "/api/v1/account/bills", nil) }()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("did not query")
	}
	rec := trendRequest(reader, "DELETE", testHistoryRoute+"&revision=enabled", nil)
	close(finish)
	historyResponse(t, rec)
	if res := <-done; res.Code != 200 || !strings.Contains(res.Body.String(), "history_warning") {
		t.Fatal("stale result not reported")
	}
	if h, _ := reader.updateHistory(scope, nil); len(h.Points) > 0 {
		t.Fatal("repopulated erased history")
	}
}

func TestBillHistoryRetentionAndIsolation(t *testing.T) {
	dir := privateTestDir(t)
	store := newFakeStore()
	store.cfg.Profiles["another"] = config.Profile{Username: "other-account"}
	a := testBillServer(t, dir, store, &fakeGateway{})
	b := testBillServer(t, dir, store, &fakeGateway{})
	here, _ := a.billScope("campus")
	other, _ := a.billScope("another")
	now := time.Now().In(campusTime)
	var wg sync.WaitGroup
	for i, server := range []*Server{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			scope := []billScope{here, other}[i]
			_, err := server.updateHistory(scope, func(h *billHistory) error {
				h.Enabled = true
				h.Months = 3
				h.Revision = "set"
				h.Points = []billPoint{{Key: scope.key, Date: now.Format("2006-01")}, {Key: "old", Date: now.AddDate(-1, 0, 0).Format("2006-01")}}
				return nil
			})
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	for _, scope := range []billScope{here, other} {
		h, err := a.updateHistory(scope, nil)
		if err != nil || len(h.Points) != 1 || h.Points[0].Key != scope.key {
			t.Fatal("wrong scope or retention", err)
		}
	}
	store.cfg.Profiles["campus"] = config.Profile{Username: "replacement"}
	a.pruneBillHistory()
	if _, err := a.updateHistory(here, nil); !errors.Is(err, errHistoryChanged) {
		t.Fatal("orphaned data retained")
	}
	if h, _ := a.updateHistory(other, nil); len(h.Points) != 1 {
		t.Fatal("removed unrelated entry")
	}
}

func TestDamagedBillHistoryDoesNotBreakOnlineBills(t *testing.T) {
	g := &billGateway{list: func() []ipgw.BillRecord {
		return []ipgw.BillRecord{{ID: "one", Date: time.Now().In(campusTime).Format("2006-01"), TrafficBytes: 12}}
	}}
	s := testBillServer(t, privateTestDir(t), newFakeStore(), g)
	if err := config.UpdatePrivateCache(s.historyPath(), func([]byte) ([]byte, error) { return []byte("{"), nil }); err != nil {
		t.Fatal(err)
	}
	if rec := trendRequest(s, "GET", testHistoryRoute, nil); rec.Code != 500 {
		t.Fatal("expected a storage failure")
	}
	res := trendRequest(s, "GET", "/api/v1/account/bills", nil)
	if res.Code != 200 || !strings.Contains(res.Body.String(), "history_warning") || !strings.Contains(res.Body.String(), "records") {
		t.Fatal("online results lost")
	}
}

func TestBillHistoryRequiresManagementSession(t *testing.T) {
	s, err := NewServer(Options{Gateway: &fakeGateway{}, Store: newFakeStore(), AdminToken: t.Name()})
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		if rec := trendRequest(s, method, testHistoryRoute, nil); rec.Code != 401 {
			t.Fatal(method, rec.Code)
		}
	}
}

func TestBillHistoryUsesCampusCalendar(t *testing.T) {
	h := billHistory{Enabled: true, Months: 3}
	h.merge([]billPoint{
		{Key: "old", Date: "2025-12-31 23:59"},
		{Key: "first", Date: "2025-12-31T16:00:00Z"},
		{Key: "current", Date: "2026-03-01 00:05"},
	}, time.Date(2026, 2, 28, 16, 1, 0, 0, time.UTC))
	if len(h.Points) != 2 || h.Points[0].Key != "first" || h.Points[1].Key != "current" {
		t.Fatal("wrong campus month boundary")
	}
}
