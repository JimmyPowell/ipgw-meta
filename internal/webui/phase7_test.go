package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
)

type multiNICGateway struct {
	fakeGateway
	mu           sync.Mutex
	ifaces       []ipgw.Interface
	logoutBindIP []string
	statusCalls  int
}

func (g *multiNICGateway) Status(ctx context.Context, opts app.RequestOptions) (ipgw.Status, error) {
	g.mu.Lock()
	g.statusCalls++
	g.mu.Unlock()
	return g.fakeGateway.Status(ctx, opts)
}

func (g *multiNICGateway) Logout(ctx context.Context, opts app.RequestOptions) (ipgw.LogoutResult, error) {
	g.mu.Lock()
	g.logoutBindIP = append(g.logoutBindIP, opts.BindIP)
	g.mu.Unlock()
	return g.fakeGateway.Logout(ctx, opts)
}

func (g *multiNICGateway) ListInterfaces(_ context.Context) ([]ipgw.Interface, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	cp := make([]ipgw.Interface, len(g.ifaces))
	copy(cp, g.ifaces)
	return cp, nil
}

func TestHandleStatusNoLocalNetworkReturnsStructuredOK(t *testing.T) {
	origLister := activeLocalIPv4Lister
	activeLocalIPv4Lister = func() ([]string, error) { return nil, nil }
	t.Cleanup(func() { activeLocalIPv4Lister = origLister })

	gw := &multiNICGateway{}
	srv, err := NewServer(Options{
		ListenAddr: "127.0.0.1:0",
		Gateway:    gw,
		Store:      newFakeStore(),
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/status", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status HTTP code = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var env struct {
		OK   bool          `json:"ok"`
		Data StatusPayload `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !env.OK {
		t.Fatal("expected ok=true")
	}
	if env.Data.Network != ipgw.NetworkUnreachable {
		t.Fatalf("network = %q, want unreachable", env.Data.Network)
	}
	if env.Data.LocalNetwork != LocalNetworkNone {
		t.Fatalf("local_network = %q, want %q", env.Data.LocalNetwork, LocalNetworkNone)
	}
	if gw.statusCalls != 0 {
		t.Fatalf("expected gateway.Status not to be called when host has no local IPv4, got %d calls", gw.statusCalls)
	}
}

func TestHandleStatusGatewayNetworkErrorReturnsUnreachableOK(t *testing.T) {
	origLister := activeLocalIPv4Lister
	activeLocalIPv4Lister = func() ([]string, error) { return []string{"eth0=192.0.2.10"}, nil }
	t.Cleanup(func() { activeLocalIPv4Lister = origLister })

	gw := &multiNICGateway{
		fakeGateway: fakeGateway{
			statusErr: &ipgw.Error{Code: ipgw.CodeNetwork, Message: "dial tcp timeout", Retryable: true},
		},
	}
	srv, err := NewServer(Options{
		ListenAddr: "127.0.0.1:0",
		Gateway:    gw,
		Store:      newFakeStore(),
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/status", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status HTTP code = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var env struct {
		OK   bool          `json:"ok"`
		Data StatusPayload `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if env.Data.Network != ipgw.NetworkUnreachable || env.Data.LocalNetwork != LocalNetworkAvailable {
		t.Fatalf("got network=%q local_network=%q, want unreachable/available", env.Data.Network, env.Data.LocalNetwork)
	}
}

func TestHandleLogoutAllPerInterfaceAndFallback(t *testing.T) {
	origLister := activeLocalIPv4Lister
	activeLocalIPv4Lister = func() ([]string, error) { return []string{"eth0=192.0.2.10"}, nil }
	t.Cleanup(func() { activeLocalIPv4Lister = origLister })

	gw := &multiNICGateway{
		fakeGateway: fakeGateway{
			status:    ipgw.Status{Network: ipgw.NetworkReachable, Session: ipgw.SessionOffline},
			logoutRes: ipgw.LogoutResult{Outcome: ipgw.LogoutLoggedOut},
		},
		ifaces: []ipgw.Interface{
			{Name: "WLAN", Index: 1, IP: netip.MustParseAddr("192.0.2.10")},
			{Name: "Ethernet", Index: 2, IP: netip.MustParseAddr("198.51.100.20")},
		},
	}
	srv, err := NewServer(Options{
		ListenAddr: "127.0.0.1:0",
		Gateway:    gw,
		Store:      newFakeStore(),
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/logout/all", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("logout/all HTTP code = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var env struct {
		OK   bool `json:"ok"`
		Data struct {
			Total     int             `json:"total"`
			Succeeded int             `json:"succeeded"`
			Failed    int             `json:"failed"`
			Results   []logoutAllItem `json:"results"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !env.OK || env.Data.Total != 2 || env.Data.Succeeded != 2 || env.Data.Failed != 0 {
		t.Fatalf("unexpected logout/all summary: %+v", env.Data)
	}
	if len(gw.logoutBindIP) != 2 || gw.logoutBindIP[0] != "192.0.2.10" || gw.logoutBindIP[1] != "198.51.100.20" {
		t.Fatalf("unexpected logout bind IPs: %v", gw.logoutBindIP)
	}

	// Fallback to default route when no interfaces are returned.
	gw.ifaces = nil
	gw.logoutBindIP = nil
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/logout/all", nil)
	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("fallback logout/all HTTP code = %d, want 200", rec2.Code)
	}
	if len(gw.logoutBindIP) != 1 || gw.logoutBindIP[0] != "" {
		t.Fatalf("expected fallback default route logout, got %v", gw.logoutBindIP)
	}
}

func TestPreferencesConfirmBeforeLogoutDefaultAndPersist(t *testing.T) {
	dir := privateTestDir(t)
	// Legacy state file without confirm_before_logout should default to true.
	legacyJSON := `{"preferences":{"silent_start":false,"close_to_tray":true,"default_qr_provider":"neu"}}`
	if err := os.WriteFile(filepath.Join(dir, "webui-state.json"), []byte(legacyJSON), 0o600); err != nil {
		t.Fatalf("write legacy state: %v", err)
	}

	srv, err := NewServer(Options{
		ListenAddr:    "127.0.0.1:0",
		Gateway:       &fakeGateway{},
		Store:         newFakeStore(),
		ConfigBaseDir: dir,
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	// GET should return confirm_before_logout=true.
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/preferences", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET preferences = %d", rec.Code)
	}
	var getEnv struct {
		Data Preferences `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &getEnv); err != nil {
		t.Fatalf("unmarshal GET: %v", err)
	}
	if getEnv.Data.ConfirmBeforeLogout == nil || !*getEnv.Data.ConfirmBeforeLogout {
		t.Fatalf("expected legacy default confirm_before_logout=true, got %v", getEnv.Data.ConfirmBeforeLogout)
	}

	// PUT confirm_before_logout=false should persist.
	body := bytes.NewBufferString(`{"silent_start":false,"close_to_tray":true,"default_qr_provider":"neu","confirm_before_logout":false}`)
	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, httptest.NewRequest(http.MethodPut, "/api/v1/preferences", body))
	if rec2.Code != http.StatusOK {
		t.Fatalf("PUT preferences = %d; body=%s", rec2.Code, rec2.Body.String())
	}

	reloaded := NewStateStore(dir).Preferences()
	if reloaded.ConfirmBeforeLogout == nil || *reloaded.ConfirmBeforeLogout {
		t.Fatalf("expected persisted confirm_before_logout=false, got %v", reloaded.ConfirmBeforeLogout)
	}
}

func TestExtractStatusPayload(t *testing.T) {
	st, ok := ExtractStatusPayload(ipgw.Status{Network: ipgw.NetworkReachable, Session: ipgw.SessionOnline, Username: "alice"})
	if !ok || st.Username != "alice" || st.LocalNetwork != "" {
		t.Fatalf("unexpected extracted ipgw.Status: %+v ok=%v", st, ok)
	}
	st2, ok := ExtractStatusPayload(StatusPayload{
		Status:       ipgw.Status{Network: ipgw.NetworkUnreachable, Session: ipgw.SessionUnknown},
		LocalNetwork: LocalNetworkNone,
	})
	if !ok || st2.LocalNetwork != LocalNetworkNone {
		t.Fatalf("unexpected extracted StatusPayload: %+v ok=%v", st2, ok)
	}
}

func TestChangelogFreshInstallUpgradeAndMarkSeen(t *testing.T) {
	origFetch := fetchUIChangelogFn
	fetchCalls := 0
	fetchUIChangelogFn = func(_ context.Context, _ string, limit int) ([]ReleaseNoteItem, error) {
		fetchCalls++
		return []ReleaseNoteItem{
			{TagName: "ui-v0.1.7-beta", Name: "UI v0.1.7 Beta", Body: "- Improved status and UI"},
			{TagName: "ui-v0.1.6-beta", Name: "UI v0.1.6 Beta", Body: "- Added network watcher"},
		}, nil
	}
	t.Cleanup(func() { fetchUIChangelogFn = origFetch })

	dir := privateTestDir(t)
	// 1. Fresh install on ui-v0.1.6-beta should silently record last_seen_version and NOT prompt.
	srv1, err := NewServer(Options{
		ListenAddr:    "127.0.0.1:0",
		Version:       "ui-v0.1.6-beta",
		Gateway:       &fakeGateway{},
		Store:         newFakeStore(),
		ConfigBaseDir: dir,
	})
	if err != nil {
		t.Fatalf("NewServer(1): %v", err)
	}
	rec1 := httptest.NewRecorder()
	srv1.Handler().ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/api/v1/update/changelog?only_check=1", nil))
	if rec1.Code != http.StatusOK {
		t.Fatalf("fresh install changelog status = %d", rec1.Code)
	}
	var env1 struct {
		OK   bool              `json:"ok"`
		Data ChangelogResponse `json:"data"`
	}
	if err := json.Unmarshal(rec1.Body.Bytes(), &env1); err != nil {
		t.Fatalf("unmarshal fresh install: %v", err)
	}
	if env1.Data.ShouldShowWhatsNew {
		t.Fatal("fresh install should not auto-show What's New")
	}
	if fetchCalls != 0 {
		t.Fatalf("only_check=1 on fresh install should skip remote fetch, got %d calls", fetchCalls)
	}

	// 2. Upgrading to ui-v0.1.7-beta should trigger should_show_whats_new=true and fetch releases.
	srv2, err := NewServer(Options{
		ListenAddr:    "127.0.0.1:0",
		Version:       "ui-v0.1.7-beta",
		Gateway:       &fakeGateway{},
		Store:         newFakeStore(),
		ConfigBaseDir: dir,
	})
	if err != nil {
		t.Fatalf("NewServer(2): %v", err)
	}
	rec2 := httptest.NewRecorder()
	srv2.Handler().ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/api/v1/update/changelog?only_check=1", nil))
	if rec2.Code != http.StatusOK {
		t.Fatalf("upgrade changelog status = %d", rec2.Code)
	}
	var env2 struct {
		OK   bool              `json:"ok"`
		Data ChangelogResponse `json:"data"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &env2); err != nil {
		t.Fatalf("unmarshal upgrade: %v", err)
	}
	if !env2.Data.ShouldShowWhatsNew || len(env2.Data.Releases) != 1 || env2.Data.Releases[0].TagName != "ui-v0.1.7-beta" {
		t.Fatalf("expected should_show_whats_new=true with 1 incremental release (ui-v0.1.7-beta), got %+v", env2.Data)
	}

	// Manual changelog request (without only_check=1) should return the full recent release list.
	recManual := httptest.NewRecorder()
	srv2.Handler().ServeHTTP(recManual, httptest.NewRequest(http.MethodGet, "/api/v1/update/changelog", nil))
	var envManual struct {
		Data ChangelogResponse `json:"data"`
	}
	if err := json.Unmarshal(recManual.Body.Bytes(), &envManual); err != nil {
		t.Fatalf("unmarshal manual changelog: %v", err)
	}
	if len(envManual.Data.Releases) != 2 {
		t.Fatalf("expected manual changelog to return all 2 releases, got %d", len(envManual.Data.Releases))
	}

	// 3. Marking seen should suppress subsequent auto-prompts.
	recSeen := httptest.NewRecorder()
	srv2.Handler().ServeHTTP(recSeen, httptest.NewRequest(http.MethodPost, "/api/v1/update/changelog/seen", nil))
	if recSeen.Code != http.StatusOK {
		t.Fatalf("mark seen status = %d", recSeen.Code)
	}
	rec3 := httptest.NewRecorder()
	srv2.Handler().ServeHTTP(rec3, httptest.NewRequest(http.MethodGet, "/api/v1/update/changelog?only_check=1", nil))
	var env3 struct {
		Data ChangelogResponse `json:"data"`
	}
	if err := json.Unmarshal(rec3.Body.Bytes(), &env3); err != nil {
		t.Fatalf("unmarshal post-seen: %v", err)
	}
	if env3.Data.ShouldShowWhatsNew {
		t.Fatal("expected should_show_whats_new=false after marking seen")
	}
}

func TestExtractChangelogSummary(t *testing.T) {
	t.Run("explicit markers win", func(t *testing.T) {
		raw := "## IPGW-Meta UI ui-v0.1.8-beta\n\n<!-- changelog-start -->\n### 本次更新\n- 新增移动端自适应\n<!-- changelog-end -->\n\n### 快速安装\n```bash\ncurl ...\n```"
		got := extractChangelogSummary(raw)
		if !strings.Contains(got, "新增移动端自适应") {
			t.Fatalf("expected marker content, got %q", got)
		}
		if strings.Contains(got, "快速安装") || strings.Contains(got, "IPGW-Meta UI") {
			t.Fatalf("expected boilerplate stripped, got %q", got)
		}
	})

	t.Run("legacy template strips install and first-run boilerplate", func(t *testing.T) {
		raw := "## IPGW-Meta 桌面客户端（GUI）与 WebUI `ui-v0.1.7-beta`\n\n> [!NOTE]\n> 本版本属于 UI 独立版本线。\n\n### 本次更新\n- 修复断网恢复感知\n\n### 核心功能\n- 跨平台桌面端\n\n---\n\n### 快速安装\n```powershell\nirm https://example.com/install.ps1 | iex\n```\n\n### 首次运行提示\n- macOS xattr"
		got := extractChangelogSummary(raw)
		if !strings.Contains(got, "修复断网恢复感知") {
			t.Fatalf("expected change summary kept, got %q", got)
		}
		if strings.Contains(got, "核心功能") || strings.Contains(got, "快速安装") || strings.Contains(got, "首次运行提示") {
			t.Fatalf("expected generic features and install boilerplate removed, got %q", got)
		}
	})

	t.Run("utf8 safe truncation", func(t *testing.T) {
		longZH := strings.Repeat("更新日志测试", 500) // 3000 runes
		got := extractChangelogSummary(longZH)
		if !strings.HasSuffix(got, "\n…") {
			t.Fatalf("expected ellipsis suffix on truncated text")
		}
		if len([]rune(got)) > maxChangelogSummaryRune+5 {
			t.Fatalf("truncated rune length too large: %d", len([]rune(got)))
		}
	})
}

func TestProfileEditPreservesReferenceWithoutSecretAndKeepAliveRuleEdit(t *testing.T) {
	store := newFakeStore()
	srv, err := NewServer(Options{
		ListenAddr:    "127.0.0.1:0",
		Gateway:       &fakeGateway{},
		Store:         store,
		ConfigBaseDir: privateTestDir(t),
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	// Edit existing profile "campus" without passing secret: updates username & bind_ip while keeping env reference.
	editBody := bytes.NewBufferString(`{"name":"campus","username":"20269999","provider":"env","reference":"IPGW_PASS","bind_ip":"192.0.2.55","set_default":true}`)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/profiles", editBody))
	if rec.Code != http.StatusOK {
		t.Fatalf("profile edit status = %d; body=%s", rec.Code, rec.Body.String())
	}
	cfg, _, _ := store.Load()
	gotProfile := cfg.Profiles["campus"]
	if gotProfile.Username != "20269999" || gotProfile.Network.BindIP != "192.0.2.55" || gotProfile.Credential.Reference != "IPGW_PASS" {
		t.Fatalf("unexpected updated profile: %+v", gotProfile)
	}

	// Create and then edit a keepalive rule by ID.
	addRuleBody := bytes.NewBufferString(`{"name":"Dorm","enabled":true,"profile":"campus","bind_ip":"","interval_seconds":60,"auto_switch":false}`)
	recAdd := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recAdd, httptest.NewRequest(http.MethodPost, "/api/v1/keepalive/rules", addRuleBody))
	if recAdd.Code != http.StatusOK {
		t.Fatalf("add rule status = %d; body=%s", recAdd.Code, recAdd.Body.String())
	}
	var addEnv struct {
		Data KeepAliveSnapshot `json:"data"`
	}
	if err := json.Unmarshal(recAdd.Body.Bytes(), &addEnv); err != nil {
		t.Fatalf("unmarshal add rule: %v", err)
	}
	var targetID string
	for _, r := range addEnv.Data.Rules {
		if r.Rule.Name == "Dorm" {
			targetID = r.Rule.ID
			break
		}
	}
	if targetID == "" {
		t.Fatalf("created rule Dorm not found in %+v", addEnv.Data.Rules)
	}

	editRulePayload, _ := json.Marshal(KeepAliveRule{
		ID:              targetID,
		Name:            "Lab Wi-Fi",
		Enabled:         true,
		Profile:         "campus",
		BindIP:          "192.0.2.55",
		IntervalSeconds: 120,
		AutoSwitch:      true,
	})
	recEdit := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recEdit, httptest.NewRequest(http.MethodPost, "/api/v1/keepalive/rules", bytes.NewReader(editRulePayload)))
	if recEdit.Code != http.StatusOK {
		t.Fatalf("edit rule status = %d; body=%s", recEdit.Code, recEdit.Body.String())
	}
	var editEnv struct {
		Data KeepAliveSnapshot `json:"data"`
	}
	if err := json.Unmarshal(recEdit.Body.Bytes(), &editEnv); err != nil {
		t.Fatalf("unmarshal edit rule: %v", err)
	}
	found := false
	for _, r := range editEnv.Data.Rules {
		if r.Rule.ID == targetID {
			found = true
			if r.Rule.Name != "Lab Wi-Fi" || r.Rule.BindIP != "192.0.2.55" || r.Rule.IntervalSeconds != 120 || !r.Rule.AutoSwitch {
				t.Fatalf("unexpected edited rule: %+v", r.Rule)
			}
		}
	}
	if !found {
		t.Fatalf("edited rule %q not found", targetID)
	}
}
