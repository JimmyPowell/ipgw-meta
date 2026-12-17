package webui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadAndSaveWebConfig(t *testing.T) {
	dir := privateTestDir(t)
	path := filepath.Join(dir, "ipgw-web.yaml")

	// First load creates default template on disk.
	cfg, err := LoadWebConfig(path, true)
	if err != nil {
		t.Fatalf("LoadWebConfig(create): %v", err)
	}
	if cfg.TrustProxy || !cfg.ClickjackingEnabled() {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}

	// Save custom settings and reload.
	cj := false
	custom := WebConfig{
		Listen:                 "0.0.0.0:19234",
		TrustProxy:             true,
		TrustedProxies:         []string{"127.0.0.1", "172.16.0.0/12"},
		AllowedOrigins:         []string{"https://*.zspace.cn", "nas.local:8443"},
		ClickjackingProtection: &cj,
	}
	if err := SaveWebConfig(path, custom); err != nil {
		t.Fatalf("SaveWebConfig: %v", err)
	}
	reloaded, err := LoadWebConfig(path, false)
	if err != nil {
		t.Fatalf("LoadWebConfig(reload): %v", err)
	}
	if !reloaded.TrustProxy || reloaded.ClickjackingEnabled() {
		t.Fatalf("reloaded flags mismatch: %+v", reloaded)
	}
	if len(reloaded.TrustedProxies) != 2 || len(reloaded.AllowedOrigins) != 2 {
		t.Fatalf("reloaded slices mismatch: %+v", reloaded)
	}

	// Invalid CIDR and overly broad '*' must be rejected.
	if err := ValidateWebConfig(WebConfig{TrustedProxies: []string{"not-an-ip"}}); err == nil {
		t.Fatal("expected invalid CIDR error")
	}
	if err := ValidateWebConfig(WebConfig{AllowedOrigins: []string{"*"}}); err == nil {
		t.Fatal("expected overly broad wildcard error")
	}
}

func TestSecurityPolicyReverseProxyOriginAndClickjacking(t *testing.T) {
	token := "zspace-test-admin-token-123456"
	dir := privateTestDir(t)
	cfgPath := filepath.Join(dir, "ipgw-web.yaml")

	srv, err := NewServer(Options{
		ListenAddr:    "0.0.0.0:19234",
		AdminToken:    token,
		ConfigBaseDir: dir,
		WebConfigPath: cfgPath,
		Gateway:       &fakeGateway{},
		Store:         newFakeStore(),
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	// 1. Default policy rejects ZSpace proxy request where Host is rewritten to internal IP.
	loginPayload := []byte(`{"token":"` + token + `"}`)
	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/session", bytes.NewReader(loginPayload))
	req1.Host = "192.168.1.10:19234"
	req1.RemoteAddr = "172.17.0.1:54321"
	req1.Header.Set("Origin", "https://abc.zspace.cn")
	req1.Header.Set("X-Forwarded-Host", "abc.zspace.cn")
	req1.Header.Set("X-Forwarded-Proto", "https")
	rec1 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusForbidden {
		t.Fatalf("expected 403 before enabling trust_proxy, got %d (%s)", rec1.Code, rec1.Body.String())
	}
	if rec1.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("expected X-Frame-Options: DENY by default, got %q", rec1.Header().Get("X-Frame-Options"))
	}

	// 2. Authenticate via Bearer token and hot-update web-config via PUT /api/v1/system/web-config.
	putBody := []byte(`{
		"trust_proxy": true,
		"trusted_proxies": ["172.16.0.0/12"],
		"allowed_origins": ["https://*.zspace.cn"],
		"clickjacking_protection": false
	}`)
	reqPut := httptest.NewRequest(http.MethodPut, "/api/v1/system/web-config", bytes.NewReader(putBody))
	reqPut.Header.Set("Authorization", "Bearer "+token)
	recPut := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recPut, reqPut)
	if recPut.Code != http.StatusOK {
		t.Fatalf("PUT /api/v1/system/web-config failed: %d %s", recPut.Code, recPut.Body.String())
	}

	// 3. Same ZSpace proxy request now succeeds, sets Secure cookie, and omits X-Frame-Options.
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/session", bytes.NewReader(loginPayload))
	req2.Host = "192.168.1.10:19234"
	req2.RemoteAddr = "172.17.0.1:54321"
	req2.Header.Set("Origin", "https://abc.zspace.cn")
	req2.Header.Set("X-Forwarded-Host", "abc.zspace.cn")
	req2.Header.Set("Forwarded", `for=1.2.3.4;proto=https;host="abc.zspace.cn"`)
	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 after enabling trust_proxy, got %d (%s)", rec2.Code, rec2.Body.String())
	}
	if rec2.Header().Get("X-Frame-Options") != "" {
		t.Fatalf("expected X-Frame-Options omitted when clickjacking_protection=false, got %q", rec2.Header().Get("X-Frame-Options"))
	}
	cookies := rec2.Result().Cookies()
	if len(cookies) == 0 || !cookies[0].Secure {
		t.Fatalf("expected Secure session cookie behind HTTPS proxy, got %+v", cookies)
	}

	// 4. Even without X-Forwarded-Host, wildcard allowed_origins matches https://sub.zspace.cn.
	req3 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/session", bytes.NewReader(loginPayload))
	req3.Host = "192.168.1.10:19234"
	req3.RemoteAddr = "192.168.1.2:55555"
	req3.Header.Set("Origin", "https://sub.zspace.cn")
	rec3 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("expected wildcard allowed_origins to pass, got %d (%s)", rec3.Code, rec3.Body.String())
	}

	// 5. Unrelated evil origin is still rejected with 403!
	req4 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/session", bytes.NewReader(loginPayload))
	req4.Host = "192.168.1.10:19234"
	req4.RemoteAddr = "172.17.0.1:54321"
	req4.Header.Set("Origin", "https://evil.attacker.test")
	req4.Header.Set("X-Forwarded-Host", "abc.zspace.cn")
	rec4 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec4, req4)
	if rec4.Code != http.StatusForbidden {
		t.Fatalf("expected evil cross-origin to be rejected with 403, got %d", rec4.Code)
	}
	if !strings.Contains(rec4.Body.String(), "IPGW_WEB_TRUST_PROXY") {
		t.Fatalf("expected actionable Chinese/env hint in 403 body, got %s", rec4.Body.String())
	}

	// 6. GET /api/v1/system/web-config returns persisted state.
	reqGet := httptest.NewRequest(http.MethodGet, "/api/v1/system/web-config", nil)
	reqGet.Header.Set("Authorization", "Bearer "+token)
	recGet := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recGet, reqGet)
	if recGet.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/system/web-config failed: %d", recGet.Code)
	}
	var env struct {
		Data WebConfigResponse `json:"data"`
	}
	if err := json.Unmarshal(recGet.Body.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal web-config: %v", err)
	}
	if !env.Data.Config.TrustProxy || env.Data.Config.ClickjackingEnabled() {
		t.Fatalf("unexpected web-config response: %+v", env.Data)
	}
}
