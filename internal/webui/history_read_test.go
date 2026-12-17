package webui

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func historyReadRequest(s *Server, op string, body []byte, window string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", historyPrefix+op, bytes.NewReader(body))
	req.Header.Set("X-History-Window", window)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.handleHistory(w, req)
	return w
}

// Include lookup, attachment, policy checks, response encoding and teardown.
// Increasing the number of archived accounts never changes the target's rows.
func BenchmarkHistoryRead(b *testing.B) {
	for _, n := range []int{1000, 10000, 100000} {
		b.Run(fmt.Sprintf("rows%d", n), func(b *testing.B) {
			store := newFakeStore()
			u := store.cfg.Profiles["campus"].Username
			a := accountKey(u)
			s, e := NewServer(Options{ConfigBaseDir: privateTestDir(b), Gateway: &fakeGateway{}, Store: store})
			if e != nil {
				b.Fatal(e)
			}
			defer s.closeHistory()
			e = s.historyTx(true, func(tx *sql.Tx) error {
				if err := savePolicy(tx, a, policy{User: u, Revision: "fixture", Months: map[string]int{"usage": 12}, Since: map[string]string{}}); err != nil {
					return err
				}
				for i := range 2 {
					t := time.Date(2026, 2, 2, 2+i, 0, 0, 0, campusTime)
					row := historyRow{Kind: "snapshots", Source: "package", Date: localDay(t), At: stamp(t), Observed: t.UnixMilli(), Value: int64(i + 1)}
					row.Key = row.identity()
					if err := insertRow(tx, a, "", row, true, false); err != nil {
						return err
					}
				}
				_, err := tx.Exec(`WITH RECURSIVE samples(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM samples WHERE i<?)
                    INSERT INTO vault.records SELECT ?,'usage',printf('%064x',i),date('2026-01-01','+'||(i%365)||' day'),
                    printf('%010d',i),i,'','','',json_object('kind','usage','value',i) FROM samples`, n, a)
				return err
			})
			if e != nil {
				b.Fatal(e)
			}
			for _, accounts := range []int{1, 10, 100} {
				if e = s.historyTx(false, func(tx *sql.Tx) error {
					for i := 1; i < accounts; i++ {
						name := fmt.Sprintf("sample-%d", i)
						if err := savePolicy(tx, accountKey(name), policy{User: name, Archived: true, Revision: "fixture", Months: map[string]int{}, Since: map[string]string{}}); err != nil {
							return err
						}
					}
					return nil
				}); e != nil {
					b.Fatal(e)
				}
				for _, op := range []string{"records", "statistics", "snapshots", "preview"} {
					b.Run(fmt.Sprintf("accounts%d/%s", accounts, op), func(b *testing.B) {
						request := historyRequest{Account: a, Filter: historyFilter{Kind: "usage", Page: 5, Size: 50}}
						if op == "snapshots" {
							request.Filter = historyFilter{Kind: "snapshots", Source: "package"}
							request.Action = "recent"
						}
						if op == "preview" {
							request.Months = map[string]int{"usage": 12}
						}
						body, err := json.Marshal(request)
						if err != nil {
							b.Fatal(err)
						}
						b.ReportAllocs()
						for b.Loop() {
							if w := historyReadRequest(s, op, body, "read-benchmark-window"); w.Code != 200 {
								b.Fatal(w.Code)
							}
						}
					})
				}
			}
		})
	}
}

func TestScopedHistoryReads(t *testing.T) {
	store := newFakeStore()
	dir := privateTestDir(t)
	s := testBillServer(t, dir, store, &fakeGateway{})
	defer s.closeHistory()
	other := testBillServer(t, dir, store, &fakeGateway{})
	defer other.closeHistory()
	const window = "local-test-window-001"
	user := store.cfg.Profiles["campus"].Username
	id := accountKey(user)
	s.history.acquire = func(string) (func(), error) {
		t.Fatal("read attempted job admission")
		return nil, nil
	}
	query := func(op, account, win string, want int) string {
		t.Helper()
		q := historyRequest{Account: account, Filter: historyFilter{Kind: "usage"}, Months: map[string]int{"usage": 0}}
		if op == "snapshots" {
			q.Action = "recent"
			q.Filter = historyFilter{Kind: "snapshots", Source: "package"}
		}
		body, err := json.Marshal(q)
		if err != nil {
			t.Fatal(err)
		}
		w := historyReadRequest(s, op, body, win)
		if w.Code != want {
			t.Fatalf("%s status %d want %d", op, w.Code, want)
		}
		return w.Body.String()
	}
	ops := []string{"preview", "records", "statistics", "snapshots"}
	for _, op := range ops {
		query(op, id, window, 200)
		query(op, accountKey("unknown"), window, 409)
	}
	save := func(s *Server, a, win string, durable bool, value int64) {
		t.Helper()
		if e := s.historyTx(true, func(tx *sql.Tx) error {
			now := time.Now()
			r := historyRow{Kind: "usage", Date: localDay(now), At: stamp(now), Value: value, Observed: now.UnixMilli(), Key: fmt.Sprint(value)}
			return insertRow(tx, a, digest("window", win), r, durable, false)
		}); e != nil {
			t.Fatal(e)
		}
	}
	save(s, id, window, false, 9991)
	save(s, id, "other-test-window-002", false, 9992)
	save(s, accountKey("other"), window, false, 9993)
	check := func(op string, want []string) {
		t.Helper()
		out := query(op, id, window, 200)
		for _, key := range want {
			if !strings.Contains(out, key) {
				t.Errorf("%s did not include expected scoped data", op)
			}
		}
		if strings.Contains(out, `"value":9992`) || strings.Contains(out, `"value":9993`) {
			t.Errorf("%s crossed account or window", op)
		}
	}
	check("records", []string{`"total":1`, `"value":9991`})
	check("preview", []string{`"usage":1`})
	save(other, id, "", true, 1111)
	check("records", []string{`"total":2`, `"value":1111`})
	check("statistics", []string{`"value":11102`})
	delete(store.cfg.Profiles, "campus")
	query("records", id, window, 409)
	if err := other.historyTx(false, func(tx *sql.Tx) error {
		if e := savePolicy(tx, accountKey("other"), policy{User: "other", Auto: true, Months: map[string]int{"usage": 12}, Since: map[string]string{}}); e != nil {
			return e
		}
		return savePolicy(tx, id, policy{User: user, Archived: true, Months: map[string]int{}, Since: map[string]string{}})
	}); err != nil {
		t.Fatal(err)
	}
	for _, op := range ops {
		query(op, id, window, 200)
	}
	check("records", []string{`"total":2`})
}
