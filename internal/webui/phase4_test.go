package webui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
)

func TestPreferencesAndMultiNICKKeepAlivePersistence(t *testing.T) {
	dir := privateTestDir(t)
	srv, err := NewServer(Options{
		ListenAddr:    "127.0.0.1:8765",
		ConfigBaseDir: dir,
		Version:       "ui-v0.1.0",
		CoreVersion:   "v1.7.0",
		Gateway: &fakeGateway{
			status: ipgw.Status{Network: ipgw.NetworkReachable, Session: ipgw.SessionOnline, Username: "20260001"},
		},
		Store: newFakeStore(),
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	// 1. Update preferences (silent_start + close_to_tray + default_qr_provider)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/preferences", strings.NewReader(`{
		"silent_start": true,
		"close_to_tray": false,
		"default_qr_provider": "wechat"
	}`))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /preferences expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Add two independent NIC keep-alive rules sharing the same profile
	r1 := `{"id":"nic-wired","name":"有线网卡","enabled":true,"profile":"campus","bind_ip":"10.0.0.2","interval_seconds":30,"max_backoff_seconds":120,"auto_switch":false}`
	r2 := `{"id":"nic-wifi","name":"无线网卡","enabled":false,"profile":"campus","bind_ip":"10.0.0.3","interval_seconds":60,"max_backoff_seconds":300,"auto_switch":true}`
	for _, body := range []string{r1, r2} {
		req = httptest.NewRequest(http.MethodPost, "/api/v1/keepalive/rules", strings.NewReader(body))
		rec = httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST /keepalive/rules expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
	}

	// 3. Verify persisted webui-state.json exists and reloads cleanly into a new StateStore
	statePath := filepath.Join(dir, "webui-state.json")
	raw, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("expected webui-state.json to exist: %v", err)
	}
	if strings.Contains(string(raw), "password") || strings.Contains(string(raw), "secret") {
		t.Fatalf("webui-state.json must never contain secrets: %s", string(raw))
	}

	reloaded := NewStateStore(dir)
	prefs := reloaded.Preferences()
	if !prefs.SilentStart || prefs.CloseToTray || prefs.DefaultQRProvider != "wechat" {
		t.Fatalf("unexpected reloaded preferences: %+v", prefs)
	}
	rules := reloaded.KeepAliveRules()
	if len(rules) < 3 { // default + 2 added
		t.Fatalf("expected >= 3 persisted rules, got %d", len(rules))
	}

	// 4. Delete one rule
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/keepalive/rules/nic-wifi", nil)
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE /keepalive/rules/nic-wifi expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestDualVersionSemVerComparison(t *testing.T) {
	v1, ok := parseSimpleSemVer("0.1.0")
	v2, ok2 := parseSimpleSemVer("0.2.0")
	if !ok || !ok2 || compareSimpleSemVer(v2, v1) <= 0 {
		t.Fatalf("expected 0.2.0 > 0.1.0, got v1=%v v2=%v", v1, v2)
	}
	if _, bad := parseSimpleSemVer("dev"); bad {
		t.Fatal("expected dev to fail semver parsing")
	}

	// Verify /api/v1/auth/status exposes both UI version and embedded core_version
	srv, err := NewServer(Options{
		ListenAddr:  "127.0.0.1:8765",
		Version:     "ui-v0.1.0",
		CoreVersion: "v1.7.0",
		Gateway:     &fakeGateway{},
		Store:       newFakeStore(),
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/status", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	var env struct {
		OK   bool           `json:"ok"`
		Data map[string]any `json:"data"`
	}
	if err := json.NewDecoder(bytes.NewReader(rec.Body.Bytes())).Decode(&env); err != nil {
		t.Fatalf("decode auth status: %v", err)
	}
	if env.Data["version"] != "ui-v0.1.0" || env.Data["core_version"] != "v1.7.0" {
		t.Fatalf("unexpected versions in auth/status: %+v", env.Data)
	}
}
