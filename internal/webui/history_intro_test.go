package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const bundledUITag = "ui-v" + historyIntroVersion

func TestDevPreviewScopeAndUpdateCheck(t *testing.T) {
	for _, version := range []string{"dev", "dev-local"} {
		s := testBillServer(t, privateTestDir(t), newFakeStore(), &fakeGateway{})
		s.opts.Version = version
		s.opts.UIReleasesURL = "invalid"
		w := httptest.NewRecorder()
		s.handleUpdateCheck(w, httptest.NewRequest("GET", "/", nil))
		var result struct{ Data DualUpdateCheckResult }
		if e := json.Unmarshal(w.Body.Bytes(), &result); e != nil || result.Data.UI.CurrentVersion != version || result.Data.UI.Error != "" || result.Data.UI.UpdateAvailable {
			t.Fatal("dev checked releases", e)
		}
		preview := func() bool {
			w := httptest.NewRecorder()
			s.handleDevPreview(w, httptest.NewRequest("POST", "/", nil))
			var resp struct{ Data struct{ Show bool } }
			if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &resp) != nil {
				t.Fatal("preview failed")
			}
			return resp.Data.Show
		}
		if !preview() || !preview() {
			t.Fatal("preview per web load")
		}
		prefs := s.stateStore.Preferences()
		prefs.DevHistoryPreview = boolPtr(false)
		if _, e := s.stateStore.SetPreferences(prefs); e != nil || preview() {
			t.Fatal("opt out", e)
		}
		prefs.DevHistoryPreview = nil
		if _, e := s.stateStore.SetPreferences(prefs); e != nil || preview() {
			t.Fatal("old client reset opt out", e)
		}
		s.opts.Window = &testDesktopWindow{}
		prefs.DevHistoryPreview = boolPtr(true)
		prefs.WindowMode = "mini"
		if _, e := s.stateStore.SetPreferences(prefs); e != nil || preview() {
			t.Fatal("mini consumed preview", e)
		}
		prefs.WindowMode = "full"
		if _, e := s.stateStore.SetPreferences(prefs); e != nil || !preview() || preview() {
			t.Fatal("expected one desktop preview", e)
		}
		if s.stateStore.LastSeenVersion() != "" {
			t.Fatal("preview modified release state")
		}
	}
}

func TestHistoryReleaseIntroOffline(t *testing.T) {
	for _, seen := range []string{"", "ui-v0.1.16-beta", "ui-v0.2.0-beta", "ui-v0.2.1-beta", "ui-v0.2.2-beta"} {
		s := testBillServer(t, privateTestDir(t), newFakeStore(), &fakeGateway{})
		s.opts.Version = bundledUITag
		s.opts.UIReleasesURL = "invalid"
		if e := s.stateStore.SetLastSeenVersion(seen); e != nil {
			t.Fatal(e)
		}
		check := func() bool {
			w := httptest.NewRecorder()
			s.handleUpdateChangelog(w, httptest.NewRequest("GET", "/?only_check=1", nil))
			var resp struct{ Data ChangelogResponse }
			if json.Unmarshal(w.Body.Bytes(), &resp) != nil || resp.Data.Error != "" || resp.Data.CurrentVersion != s.opts.Version {
				t.Fatal("intro unavailable offline")
			}
			return resp.Data.ShouldShowWhatsNew
		}
		if !check() {
			t.Fatal("missing release note")
		}
		s.handleUpdateChangelogSeen(httptest.NewRecorder(), httptest.NewRequest("POST", "/", nil))
		if check() || s.stateStore.LastSeenVersion() != bundledUITag {
			t.Fatal("repeated release note")
		}
	}
}

func introCheck(t *testing.T, s *Server) ChangelogResponse {
	t.Helper()
	w := httptest.NewRecorder()
	s.handleUpdateChangelog(w, httptest.NewRequest("GET", "/?only_check=1&local=1", nil))
	var out struct{ Data ChangelogResponse }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
		t.Errorf("check failed %d", w.Code)
	}
	return out.Data
}
func introAction(s *Server, action, id string) int {
	w := httptest.NewRecorder()
	body, _ := json.Marshal(map[string]string{"action": action, "claim": id})
	s.handleUpdateChangelogSeen(w, httptest.NewRequest("POST", "/", strings.NewReader(string(body))))
	return w.Code
}
func TestBundledIntroduction(t *testing.T) {
	store := newFakeStore()
	s := testBillServer(t, privateTestDir(t), store, &fakeGateway{})
	const previous = "ui-v0.2.2-beta"
	s.opts.Version = previous
	s.opts.UIReleasesURL = "invalid"
	first := introCheck(t, s)
	if first.Mode != "existing" || first.Claim == "" || !introCheck(t, s).Claimed || s.stateStore.LastSeenVersion() != "" {
		t.Fatal("existing install or duplicate claim")
	}
	if introAction(s, "renew", first.Claim) != 200 || introAction(s, "release", first.Claim) != 200 {
		t.Fatal("lease")
	}
	next := introCheck(t, s)
	if next.Claim == "" || introAction(s, "seen", first.Claim) != 409 {
		t.Fatal("stale claim")
	}
	s.introduction.until = time.Now().Add(-time.Minute)
	next = introCheck(t, s)
	if introAction(s, "seen", next.Claim) != 200 || introCheck(t, s).ShouldShowWhatsNew {
		t.Fatal("acknowledgement")
	}
	s.opts.Version = normalizeUI(previous)
	if introCheck(t, s).ShouldShowWhatsNew {
		t.Fatal("prefix")
	}
	s.opts.Version = "ui-v0.1.16-beta"
	if introCheck(t, s).ShouldShowWhatsNew || introAction(s, "", "") != 200 || s.stateStore.LastSeenVersion() != previous {
		t.Fatal("rollback")
	}
	s.opts.Version = bundledUITag
	var wg sync.WaitGroup
	claims := make(chan ChangelogResponse, 6)
	for range cap(claims) {
		wg.Add(1)
		go func() { defer wg.Done(); claims <- introCheck(t, s) }()
	}
	wg.Wait()
	close(claims)
	n := 0
	for v := range claims {
		if v.Mode != "upgrade" || v.LastSeenVersion != previous || v.CurrentVersion != bundledUITag || v.Error != "" {
			t.Fatal("mode")
		}
		if v.ShouldShowWhatsNew {
			n++
			next = v
		}
	}
	if n != 1 {
		t.Fatal("concurrent claim count", n)
	}
	s.stateStore.path = s.opts.ConfigBaseDir
	if introAction(s, "seen", next.Claim) != 500 || s.stateStore.LastSeenVersion() != previous {
		t.Fatal("failed write marked as read")
	}
}
func TestNewInstallationBillingCard(t *testing.T) {
	store := newFakeStore()
	clear(store.cfg.Profiles)
	store.cfg.DefaultProfile = ""
	dir := privateTestDir(t)
	s := testBillServer(t, dir, store, &fakeGateway{})
	s.opts.Version = bundledUITag
	first := introCheck(t, s)
	again := introCheck(t, s)
	if first.Mode != "fresh" || !first.BillingIntro || first.ShouldShowWhatsNew || !again.BillingIntro || again.ShouldShowWhatsNew {
		t.Fatal("fresh install")
	}
	if introAction(s, "dismiss_billing", "") != 200 || introCheck(t, s).BillingIntro {
		t.Fatal("dismissal")
	}
	s.opts.Version = "dev-local"
	if introCheck(t, s).ShouldShowWhatsNew || s.stateStore.LastSeenVersion() != bundledUITag {
		t.Fatal("dev isolation")
	}
}

func TestInvalidStateCannotConsumeIntro(t *testing.T) {
	dir := privateTestDir(t)
	s := testBillServer(t, dir, newFakeStore(), &fakeGateway{})
	file := filepath.Join(dir, "webui-state.json")
	if err := os.WriteFile(file, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	s.stateStore = NewStateStore(dir)
	s.opts.Version = bundledUITag
	w := httptest.NewRecorder()
	s.handleUpdateChangelog(w, httptest.NewRequest("GET", "/?only_check=1&local=1", nil))
	if w.Code != 500 || s.stateStore.LastSeenVersion() != "" || s.introduction.id != "" {
		t.Fatal("read failure misidentified as fresh")
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "{" {
		t.Fatal("invalid file overwritten")
	}
}
