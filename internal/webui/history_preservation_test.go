package webui

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func privateRows(t *testing.T, s *Server, a, win, kind string) []historyRow {
	t.Helper()
	var result []historyRow
	if err := s.historyRead(context.Background(), func(tx *sql.Tx) error {
		data, e := listRecords(tx, a, win, historyFilter{Kind: kind})
		if e == nil {
			result = data.(map[string]any)["records"].([]historyRow)
		}
		return e
	}); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestRecoveryPreservesPrivateWindows(t *testing.T) {
	s := testBillServer(t, privateTestDir(t), newFakeStore(), &fakeGateway{})
	defer s.closeHistory()
	x := applyHistoryGrant(t, s, historyRequest{Action: "storage", Months: map[string]int{"daily": 12}}, nil)
	now := time.Now()
	daily := func(offset int, value, observed int64) historyRow {
		day := localDay(now.AddDate(0, 0, offset))
		r := historyRow{Kind: "daily", Date: day, At: day, Observed: now.UnixMilli() + observed, Value: value}
		r.Key = r.identity()
		return r
	}
	save := func(owner historyAccount, win string, rows ...historyRow) {
		t.Helper()
		if err := s.saveRows(owner.ID, owner.Policy.Revision, win, rows, false); err != nil {
			t.Fatal(err)
		}
	}
	save(x, "first", daily(-1, 3, -3), daily(-2, 4, -2))
	s.archive.temporary.Store(true)
	tmp := activeHistory(t, s)
	save(tmp, "first", daily(-1, 8, -1), daily(-2, 7, -2), daily(-3, 9, -1))
	save(tmp, "second", daily(-4, 10, -1))
	save(tmp, "closed", daily(-5, 11, -1))
	save(tmp, "expired", daily(-6, 12, -1))
	if err := s.releaseWindow("closed"); err != nil {
		t.Fatal(err)
	}
	if err := s.historyTx(false, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE staged SET expires=0 WHERE win='expired'; INSERT INTO window_coverage VALUES('first',?,'daily','{}',?)", x.ID, now.Add(time.Hour).Unix())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	export := func() []byte {
		w := httptest.NewRecorder()
		s.exportHistory(w, tmp, "second", historyRequest{Action: "archive"})
		if w.Code != 200 {
			t.Fatal("export", w.Code)
		}
		return w.Body.Bytes()
	}
	zipped := export()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.history.jobs = map[string]historyTask{x.ID: {cancel: cancel, window: "first"}}
	if err := s.retryHistoryStorage(context.Background()); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() == nil || len(s.history.jobs) > 0 {
		t.Fatal("pull still active")
	}
	if err := s.retryHistoryStorage(context.Background()); err != nil {
		t.Fatal(err)
	}
	for win, want := range map[string]int{"first": 3, "second": 3, "closed": 2, "expired": 2, "none": 2} {
		rows := privateRows(t, s, x.ID, win, "daily")
		if len(rows) != want {
			t.Fatalf("%s has %d rows, want %d", win, len(rows), want)
		}
		if rows[1].Value != 4 {
			t.Fatal("equal observations should prefer persisted daily reading")
		}
		if win == "first" && (rows[0].Value != 8 || rows[2].Value != 9) || win != "first" && rows[0].Value != 3 {
			t.Fatal("wrong overlap winner")
		}
	}
	if known, err := s.allKnown(context.Background(), x.ID, "first", []historyRow{daily(-3, 9, -1)}); err != nil || known {
		t.Fatal("private row used as a durable checkpoint", err)
	}
	if err := s.historyRead(context.Background(), func(tx *sql.Tx) error {
		var n int
		if e := tx.QueryRow("SELECT count(*) FROM window_coverage").Scan(&n); e != nil {
			return e
		}
		if n != 0 {
			return errors.New("stale checkpoint retained")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	x = activeHistory(t, s)
	if x.Count != 2 {
		t.Fatal("recovery changed persisted rows")
	}
	preview, err := s.readArchive(httptest.NewRequest("POST", "/", nil), x, zipped, "")
	if err != nil || preview.Added != 1 || preview.Duplicates != 0 {
		t.Fatal("temporary ZIP included other windows", err)
	}
	// Export after recovery uses the same merged view as the table.
	preview, err = s.readArchive(httptest.NewRequest("POST", "/", nil), x, export(), "")
	if err != nil || preview.Added != 1 || preview.Duplicates != 2 {
		t.Fatal("inconsistent ZIP after recovery", err)
	}
	if err = s.releaseWindow("first"); err != nil {
		t.Fatal(err)
	}
	if len(privateRows(t, s, x.ID, "first", "daily")) != 2 || len(privateRows(t, s, x.ID, "second", "daily")) != 3 {
		t.Fatal("window release leaked")
	}
	if err = s.changeHistory("clear", "second", x, historyRequest{Revision: x.Policy.Revision}); err != nil {
		t.Fatal(err)
	}
	if len(privateRows(t, s, x.ID, "second", "daily")) != 0 {
		t.Fatal("clear retained recovered data")
	}
}

func TestRecoveredRowsExcludedFromLaterGrant(t *testing.T) {
	s := testBillServer(t, privateTestDir(t), newFakeStore(), &fakeGateway{})
	defer s.closeHistory()
	s.archive.temporary.Store(true)
	x := activeHistory(t, s)
	b := historyRow{Kind: "bills", At: "unparsed", Number: "sample", Observed: time.Now().UnixMilli()}
	b.Key = b.identity()
	if e := s.saveRows(x.ID, x.Policy.Revision, "test", []historyRow{b}, false); e != nil {
		t.Fatal(e)
	}
	if err := s.retryHistoryStorage(context.Background()); err != nil {
		t.Fatal(err)
	}
	stale := historyRequest{Action: "storage", Revision: x.Policy.Revision, Months: map[string]int{"bills": 12}}
	if err := s.changeHistory("settings", "test", x, stale); !errors.Is(err, errHistoryChanged) {
		t.Fatal("stale grant accepted", err)
	}
	saved := applyHistoryGrant(t, s, stale, nil)
	if saved.Count != 0 || len(privateRows(t, s, x.ID, "test", "bills")) != 1 {
		t.Fatal("unexpected promotion or data loss")
	}
}

func TestBillUnknownDatePromotionAndExpiry(t *testing.T) {
	s := testBillServer(t, privateTestDir(t), newFakeStore(), &fakeGateway{})
	defer s.closeHistory()
	x := activeHistory(t, s)
	id := "synthetic-window-bills"
	win := digest("window", id)
	row := func(number string, when time.Time) historyRow {
		r := historyRow{Kind: "bills", Number: number, At: "unknown", Observed: when.UnixMilli(), Value: 44}
		r.Key = r.identity()
		return r
	}
	fresh := row("first", time.Now())
	old := row("second", time.Now().AddDate(-2, 0, 0))
	if err := s.saveRows(x.ID, x.Policy.Revision, win, []historyRow{fresh, old}, false); err != nil {
		t.Fatal(err)
	}
	grant := historyRequest{Action: "storage", Account: x.ID, Revision: x.Policy.Revision, Months: map[string]int{"bills": 12}}
	req := httptest.NewRequest("POST", historyPrefix+"preview", strings.NewReader(encoded(grant)))
	req.Header.Set("X-History-Window", id)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	var result struct{ Data map[string]int }
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &result) != nil || result.Data["bills"] != 1 {
		t.Fatal("wrong preview", rec.Code)
	}
	if err := s.changeHistory("settings", win, x, grant); err != nil {
		t.Fatal(err)
	}
	x = activeHistory(t, s)
	rows := privateRows(t, s, x.ID, "other", "bills")
	if x.Count != 1 || len(rows) != 1 || rows[0].At != fresh.At || rows[0].Date != "" {
		t.Fatal("stored invalid dates incorrectly")
	}
	if err := s.changeHistory("clear", win, x, historyRequest{Revision: x.Policy.Revision}); err != nil {
		t.Fatal(err)
	}
	x = activeHistory(t, s)
	if stored(x.Policy, fresh, false) || !stored(x.Policy, fresh, true) {
		t.Fatal("unknown date cannot bypass clear during incremental update")
	}
}

func TestHistoryExpiredLogoutDoesNotReleaseWindow(t *testing.T) {
	s := testBillServer(t, privateTestDir(t), newFakeStore(), &fakeGateway{})
	defer s.closeHistory()
	s.auth = newAuthManager(rand.Text())
	id := "synthetic-session-window"
	req := httptest.NewRequest("DELETE", "/api/v1/auth/session", nil)
	req.Header.Set("X-History-Window", id)
	s.Handler().ServeHTTP(httptest.NewRecorder(), req)
	if s.archive.mem != nil {
		t.Fatal("expired session affected window storage")
	}
}

func TestHistoryTransportErrors(t *testing.T) {
	s := testBillServer(t, privateTestDir(t), newFakeStore(), &fakeGateway{})
	defer s.closeHistory()
	for _, op := range []string{"capture", "sync"} {
		body, _ := json.Marshal(historyRequest{Account: "test", Password: rand.Text()})
		req := httptest.NewRequest("POST", historyPrefix+op, bytes.NewReader(body))
		req.Header.Set("X-History-Window", "synthetic-test-window")
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		if w.Code != 403 || !strings.Contains(w.Body.String(), "insecure_transport") {
			t.Fatal(op, w.Code)
		}
	}
}

func TestTemporaryZIPImportNotifiesOnlyOnCommit(t *testing.T) {
	s := testBillServer(t, privateTestDir(t), newFakeStore(), &fakeGateway{})
	defer s.closeHistory()
	s.archive.temporary.Store(true)
	x := activeHistory(t, s)
	b := historyRow{Kind: "bills", At: "unparsed", Number: "sample", Observed: time.Now().UnixMilli()}
	b.Key = b.identity()
	if err := s.saveRows(x.ID, x.Policy.Revision, "test", []historyRow{b}, false); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	s.exportHistory(w, x, "test", historyRequest{Action: "archive"})
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	if err := s.retryHistoryStorage(context.Background()); err != nil {
		t.Fatal(err)
	}
	x = applyHistoryGrant(t, s, historyRequest{Action: "storage", Months: map[string]int{"bills": 12}}, nil)
	events, stop := s.broker.Subscribe()
	defer stop()
	apply := ""
	for _, notify := range []bool{false, true, false} {
		url := historyPrefix + "import?account=" + x.ID + "&revision=" + x.Policy.Revision + "&apply=" + apply
		req := httptest.NewRequest("POST", url, bytes.NewReader(w.Body.Bytes()))
		out := httptest.NewRecorder()
		s.importHistory(out, req, "test")
		var body struct{ Data importReport }
		if out.Code != 200 || json.Unmarshal(out.Body.Bytes(), &body) != nil || body.Data.Digest == "" {
			t.Fatal(out.Code)
		}
		apply = body.Data.Digest
		select {
		case ev := <-events:
			if !notify || ev.Type != "history_changed" {
				t.Fatal("unexpected import event", ev.Type)
			}
		default:
			if notify {
				t.Fatal("missing committed import event")
			}
		}
	}
	if n := activeHistory(t, s).Count; n != 1 {
		t.Fatal(n)
	}
}

func TestRecoveryDoesNotResurrectUnboundAccount(t *testing.T) {
	store := newFakeStore()
	s := testBillServer(t, privateTestDir(t), store, &fakeGateway{})
	defer s.closeHistory()
	s.archive.temporary.Store(true)
	x := activeHistory(t, s)
	b := historyRow{Kind: "bills", At: "unparsed", Number: "sample", Observed: time.Now().UnixMilli()}
	b.Key = b.identity()
	if err := s.saveRows(x.ID, x.Policy.Revision, "first", []historyRow{b}, false); err != nil {
		t.Fatal(err)
	}
	src := store.cfg.Profiles["campus"]
	src.Username = "other"
	store.cfg.Profiles["campus"] = src
	if err := s.retryHistoryStorage(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(privateRows(t, s, x.ID, "first", "bills")) != 0 {
		t.Fatal("stale account retained")
	}
}

func TestRecoveryRespectsClearByAnotherInstance(t *testing.T) {
	dir, store := privateTestDir(t), newFakeStore()
	first := testBillServer(t, dir, store, &fakeGateway{})
	second := testBillServer(t, dir, store, &fakeGateway{})
	defer first.closeHistory()
	defer second.closeHistory()
	grant := applyHistoryGrant(t, second, historyRequest{Action: "storage", Months: map[string]int{"bills": 12}}, nil)
	first.archive.temporary.Store(true)
	tmp := activeHistory(t, first)
	r := historyRow{Kind: "bills", Number: "previous", At: "unknown", Observed: time.Now().Add(-time.Minute).UnixMilli()}
	r.Key = r.identity()
	if err := first.saveRows(tmp.ID, tmp.Policy.Revision, "test", []historyRow{r}, false); err != nil {
		t.Fatal(err)
	}
	if err := second.changeHistory("clear", "other", grant, historyRequest{Revision: grant.Policy.Revision, Filter: historyFilter{Kind: "bills"}}); err != nil {
		t.Fatal(err)
	}
	if err := first.retryHistoryStorage(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(privateRows(t, first, tmp.ID, "test", "bills")) != 0 {
		t.Fatal("recovered a record cleared by another instance")
	}
}
