package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

func TestHistorySyncSourceRecovery(t *testing.T) {
	store := newFakeStore()
	src := store.cfg.Profiles["campus"]
	manual := src
	manual.Credential = config.CredentialRef{Provider: config.ProviderPrompt}
	store.cfg.Profiles["manual"] = manual
	store.cfg.Profiles["other"] = src
	s := testBillServer(t, privateTestDir(t), store, &fakeGateway{})
	x := activeHistory(t, s)
	apply := func(op string, req historyRequest, want error) {
		t.Helper()
		req.Revision = x.Policy.Revision
		if err := s.changeHistory(op, "test", x, req); err != want {
			t.Fatalf("%s: got %v, want %v", op, err, want)
		}
		x = activeHistory(t, s)
	}
	remove := func(name, want string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodDelete, "/api/v1/profiles/"+name, nil)
		req.SetPathValue("name", name)
		w := httptest.NewRecorder()
		s.handleProfilesDelete(w, req)
		var response struct {
			Data struct {
				Account string `json:"history_account"`
				Sync    string `json:"history_sync"`
			} `json:"data"`
		}
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &response) != nil ||
			response.Data.Sync != want || (want != "" && response.Data.Account != x.ID) ||
			(want == "" && response.Data.Account != "") {
			t.Fatalf("delete %s: unexpected receipt (%d, %q)", name, w.Code, response.Data.Sync)
		}
		x = activeHistory(t, s)
	}
	// First-run confirmation must save storage and consent together, or neither.
	req := historyRequest{Auto: true, Profile: "manual", Hours: 6, Consent: true,
		Months: map[string]int{"usage": 0, "bills": 24, "recharges": 24, "daily": 12, "snapshots": 24}}
	apply("settings", req, errParams)
	if x.Policy.Auto || len(x.Policy.Months) != 0 {
		t.Fatal("partial setup after failed authorization")
	}
	req.Profile = "campus"
	apply("settings", req, nil)
	rows := historyRows([]ipgw.DailyTraffic{{Date: localDay(time.Now()), TrafficBytes: 123}})
	if err := s.saveRows(x.ID, x.Policy.Revision, "test", rows, false); err != nil {
		t.Fatal(err)
	}
	rev := x.Policy.Revision
	remove("other", "")
	if x.Policy.Revision != rev || x.Policy.Pause != "" {
		t.Fatal("unrelated deletion paused sync")
	}
	remove("campus", "paused")
	if !x.Policy.Auto || x.Policy.Pause == "" || x.Policy.Next != 0 || x.Policy.Binding != "" ||
		x.Policy.Archived || x.Count != 1 || x.Policy.accepts(rev) {
		t.Fatal("deletion did not invalidate the old source while preserving history")
	}
	if err := s.saveRows(x.ID, rev, "test", rows, false); err != errHistoryChanged {
		t.Fatal("stale write", err)
	}
	apply("settings", historyRequest{Action: "schedule", Hours: 6}, nil)
	req = historyRequest{Action: "schedule", Profile: "manual", Hours: 6, Auto: true, Consent: true}
	apply("settings", req, errParams)
	store.cfg.Profiles["replacement"] = src
	req.Profile = "replacement"
	apply("settings", req, nil)
	if !x.Policy.Auto || x.Policy.Pause != "" || len(x.Policy.Months) != 5 || x.Policy.Months["usage"] != 0 || x.Count != 1 {
		t.Fatal("reauthorization changed retention or history")
	}
	remove("manual", "")
	remove("replacement", "archived")
	if !x.Policy.Archived || x.Policy.Auto || x.Policy.Pause != "" || x.Policy.Next != 0 || x.Count != 1 {
		t.Fatal("archive")
	}
	apply("link", historyRequest{}, errParams)
	store.cfg.Profiles["replacement"] = src
	x = activeHistory(t, s)
	apply("link", historyRequest{}, nil)
	if x.Policy.Archived || x.Policy.Auto || x.Policy.Pause != "" || x.Count != 1 {
		t.Fatal("link must not resume sync")
	}
	apply("settings", req, nil)
	if !x.Policy.Auto || x.Policy.Profile != "replacement" {
		t.Fatal("could not re-enable")
	}
}

func TestHistorySyncAddCannotOverwriteProfile(t *testing.T) {
	store := newFakeStore()
	s := testBillServer(t, privateTestDir(t), store, &fakeGateway{})
	before := store.cfg.Profiles["campus"]
	req := httptest.NewRequest(http.MethodPost, "/api/v1/profiles", strings.NewReader(`{"name":"campus","username":"other","provider":"prompt","create_only":true}`))
	w := httptest.NewRecorder()
	s.handleProfilesUpsert(w, req)
	if w.Code != http.StatusConflict || store.cfg.Profiles["campus"].Username != before.Username ||
		store.cfg.Profiles["campus"].Credential.Provider != before.Credential.Provider || store.cfg.DefaultProfile != "campus" {
		t.Fatal("duplicate source must not overwrite existing profile", w.Code)
	}
}
