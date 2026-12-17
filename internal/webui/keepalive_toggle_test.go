package webui

import (
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestKeepAliveToggleAll(t *testing.T) {
	dir := privateTestDir(t)
	state := NewStateStore(dir)
	broker := NewEventBroker(10)
	m := NewKeepAliveManager(&fakeGateway{}, &fakeStore{}, broker, DefaultKeepAliveConfig(), state)
	if _, err := m.DeleteRule("default"); err != nil {
		t.Fatal(err)
	}
	if snap := m.SetAllEnabled(false); len(snap.Rules) != 0 {
		t.Fatal(snap)
	}
	if snap := m.SetAllEnabled(true); snap.EnabledCount != 1 || snap.Config.IntervalSeconds != 60 {
		t.Fatal(snap)
	}
	if err := state.SetPausedKeepAliveRuleIDs([]string{"obsolete"}); err != nil {
		t.Fatal(err)
	}
	if snap := m.SetAllEnabled(false); snap.EnabledCount != 0 || len(state.PausedKeepAliveRuleIDs()) != 0 {
		t.Fatal(snap)
	}
	if snap := m.SetAllEnabled(true); snap.EnabledCount != 1 {
		t.Fatal(snap)
	}
	if _, err := m.UpsertRule(KeepAliveRule{ID: "default"}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.UpsertRule(KeepAliveRule{ID: "B", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	events, cancel := broker.Subscribe()
	defer cancel()
	toggle := func(enabled bool) KeepAliveSnapshot {
		t.Helper()
		snap := m.SetAllEnabled(enabled)
		select {
		case ev := <-events:
			if ev.Type != EventKeepAlive {
				t.Fatal(ev.Type)
			}
		default:
			t.Fatal("missing event")
		}
		if len(events) != 0 {
			t.Fatal("extra events")
		}
		return snap
	}
	for i := 0; i < 2; i++ {
		if snap := toggle(false); snap.EnabledCount != 0 {
			t.Fatal(snap)
		}
		if ids := NewStateStore(dir).PausedKeepAliveRuleIDs(); !slices.Equal(ids, []string{"B"}) {
			t.Fatal(ids)
		}
	}
	m = NewKeepAliveManager(&fakeGateway{}, &fakeStore{}, broker, DefaultKeepAliveConfig(), NewStateStore(dir))
	if snap := toggle(true); snap.EnabledCount != 1 || !snap.Rules[1].Rule.Enabled {
		t.Fatal(snap)
	}
	if ids := NewStateStore(dir).PausedKeepAliveRuleIDs(); len(ids) != 0 {
		t.Fatal(ids)
	}
	// Repeating SetAllEnabled(true) while rules are already enabled is idempotent.
	if snap := m.SetAllEnabled(true); snap.EnabledCount != 1 || snap.Rules[0].Rule.Enabled || !snap.Rules[1].Rule.Enabled {
		t.Fatal(snap)
	}
	if snap := toggle(false); snap.EnabledCount != 0 {
		t.Fatal(snap)
	}
	if err := m.stateStore.SetPausedKeepAliveRuleIDs([]string{"deleted", "deleted", ""}); err != nil {
		t.Fatal(err)
	}
	ids := m.stateStore.PausedKeepAliveRuleIDs()
	if !slices.Equal(ids, []string{"deleted"}) {
		t.Fatal(ids)
	}
	ids[0] = "B"
	if snap := toggle(true); snap.EnabledCount != 2 {
		t.Fatal(snap)
	}
}

func TestKeepAliveToggleAllHTTP(t *testing.T) {
	srv, err := NewServer(Options{Gateway: &fakeGateway{}, Store: &fakeStore{}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		body        string
		code, count int
	}{
		{`{"enabled":true}`, 200, 1}, {`{"enabled":false}`, 200, 0}, {`{}`, 400, 0},
	} {
		req := httptest.NewRequest("POST", "/api/v1/keepalive/toggle-all", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != tc.code {
			t.Fatal(rec.Code, rec.Body.String())
		}
		if rec.Code == 200 {
			var body struct{ Data KeepAliveSnapshot }
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || len(body.Data.Rules) != 1 || body.Data.EnabledCount != tc.count {
				t.Fatal(err, rec.Body.String())
			}
		}
	}
}
