package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
	keyring "github.com/zalando/go-keyring"
)

type memoryKeyring struct {
	mu    sync.Mutex
	items map[string]string
}

func newMemoryKeyring() *memoryKeyring {
	return &memoryKeyring{items: make(map[string]string)}
}

func (m *memoryKeyring) Get(service, user string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.items[service+":"+user]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return v, nil
}

func (m *memoryKeyring) Set(service, user, password string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.items[service+":"+user] = password
	return nil
}

func (m *memoryKeyring) Delete(service, user string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.items, service+":"+user)
	return nil
}

func TestSMSLoginFlowAndCanaryLeak(t *testing.T) {
	const phoneCanary = "13800138999"
	const captchaCanary = "XY9Z"
	const codeCanary = "654321"

	gw := &fakeGateway{
		onLogin: func(ctx context.Context, opts app.LoginOptions) (ipgw.LoginResult, error) {
			if opts.Method != ipgw.AuthMethodSMS || opts.SMSInteractions == nil {
				return ipgw.LoginResult{}, errors.New("expected SMS interaction handler")
			}
			capResp, err := opts.SMSInteractions.PromptSMSCaptcha(ctx, ipgw.SMSCaptchaPrompt{
				Image:       []byte("fake-jpeg-bytes"),
				ContentType: "image/jpeg",
			})
			if err != nil {
				return ipgw.LoginResult{}, err
			}
			if capResp.Phone != phoneCanary || capResp.CaptchaCode != captchaCanary {
				return ipgw.LoginResult{}, errors.New("unexpected captcha input")
			}
			codeResp, err := opts.SMSInteractions.PromptSMSCode(ctx)
			if err != nil {
				return ipgw.LoginResult{}, err
			}
			if codeResp.Code != codeCanary {
				return ipgw.LoginResult{}, errors.New("unexpected sms code")
			}
			return ipgw.LoginResult{
				Outcome: ipgw.LoginLoggedIn,
				Status:  ipgw.Status{Network: ipgw.NetworkReachable, Session: ipgw.SessionOnline, Username: "20260001"},
			}, nil
		},
	}

	srv, err := NewServer(Options{
		ListenAddr: "127.0.0.1:8765",
		Gateway:    gw,
		Store:      newFakeStore(),
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	ch, unsub := srv.Broker().Subscribe()
	defer unsub()

	// 1. Start SMS login
	req := httptest.NewRequest(http.MethodPost, "/api/v1/login/sms/start", bytes.NewBufferString(`{"profile":"campus"}`))
	req.RemoteAddr = "127.0.0.1:50000"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d: %s", rec.Code, rec.Body.String())
	}

	// Wait for transient sms_captcha event
	waitForEvent := func(wantType string) {
		t.Helper()
		deadline := time.After(3 * time.Second)
		for {
			select {
			case ev := <-ch:
				if ev.Type == wantType {
					return
				}
			case <-deadline:
				t.Fatalf("timed out waiting for SSE event %q", wantType)
			}
		}
	}
	waitForEvent(EventSMSCaptcha)

	// 2. Submit human-entered phone + CAPTCHA
	body, _ := json.Marshal(map[string]string{"phone": phoneCanary, "captcha_code": captchaCanary})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/login/sms/captcha", bytes.NewReader(body))
	req.RemoteAddr = "127.0.0.1:50000"
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 on captcha submit, got %d: %s", rec.Code, rec.Body.String())
	}

	// Wait for waiting_code status
	deadline := time.After(3 * time.Second)
	for {
		if srv.sms.Status().State == SMSStateWaitingCode {
			break
		}
		select {
		case <-ch:
		case <-deadline:
			t.Fatalf("timed out waiting for waiting_code, got %s", srv.sms.Status().State)
		}
	}

	// 3. Submit 6-digit SMS code
	codeBody, _ := json.Marshal(map[string]string{"code": codeCanary})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/login/sms/code", bytes.NewReader(codeBody))
	req.RemoteAddr = "127.0.0.1:50000"
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 on sms code submit, got %d: %s", rec.Code, rec.Body.String())
	}

	// Wait for succeeded
	deadline = time.After(3 * time.Second)
	for {
		if srv.sms.Status().State == SMSStateSucceeded {
			break
		}
		select {
		case <-ch:
		case <-deadline:
			t.Fatalf("timed out waiting for SMSStateSucceeded, got %+v", srv.sms.Status())
		}
	}

	// Canary leak checks
	for _, endpoint := range []string{"/api/v1/login/sms/status", "/api/v1/activities"} {
		req = httptest.NewRequest(http.MethodGet, endpoint, nil)
		rec = httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		txt := rec.Body.String()
		for _, canary := range []string{phoneCanary, captchaCanary, codeCanary} {
			if strings.Contains(txt, canary) {
				t.Fatalf("canary %q leaked into %s", canary, endpoint)
			}
		}
	}
}

func TestPlaintextNonLoopbackBlocksSMSAndProfileSecret(t *testing.T) {
	const token = "admin-token-0123456789"
	srv, err := NewServer(Options{
		ListenAddr:    "0.0.0.0:8765",
		AdminToken:    token,
		ConfigBaseDir: privateTestDir(t),
		Gateway:       &fakeGateway{},
		Store:         newFakeStore(),
		Keyring:       newMemoryKeyring(),
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	cases := []struct {
		path string
		body string
	}{
		{"/api/v1/login/sms/start", `{"profile":"campus"}`},
		{"/api/v1/login/sms/captcha", `{"phone":"13800138000","captcha_code":"ABCD"}`},
		{"/api/v1/login/sms/code", `{"code":"123456"}`},
		{"/api/v1/profiles", `{"name":"p1","username":"20260001","provider":"keyring","secret":"TOP_SECRET_123"}`},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
		req.RemoteAddr = "192.168.1.99:55555"
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s: expected 403 on plaintext non-loopback HTTP, got %d: %s", tc.path, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "TOP_SECRET_123") {
			t.Fatalf("%s: secret leaked in response", tc.path)
		}
	}
}

func TestProfileSecretProvisioningKeyringAndFile(t *testing.T) {
	baseDir := privateTestDir(t)
	kr := newMemoryKeyring()
	store := newFakeStore()

	srv, err := NewServer(Options{
		ListenAddr:    "127.0.0.1:8765",
		ConfigBaseDir: baseDir,
		Gateway:       &fakeGateway{},
		Store:         store,
		Keyring:       kr,
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	// 1. Keyring provisioning (auto-generates opaque reference)
	const krSecret = "KEYRING_CANARY_SECRET_777"
	req := httptest.NewRequest(http.MethodPost, "/api/v1/profiles", strings.NewReader(`{
		"name":"desktop-kr","username":"20260002","provider":"keyring","secret":"`+krSecret+`","qr_provider":"neu"
	}`))
	req.RemoteAddr = "127.0.0.1:50001"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on keyring upsert, got %d: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), krSecret) {
		t.Fatal("keyring secret leaked in response")
	}
	cfg, _, _ := store.Load()
	p := cfg.Profiles["desktop-kr"]
	if !strings.HasPrefix(p.Credential.Reference, "profile-") {
		t.Fatalf("expected opaque keyring ref, got %q", p.Credential.Reference)
	}
	got, err := kr.Get(config.KeyringService, p.Credential.Reference)
	if err != nil || got != krSecret {
		t.Fatalf("expected secret in keyring, got err=%v", err)
	}

	// 2. File provisioning (restricted private file inside ConfigBaseDir)
	const fileSecret = "FILE_CANARY_SECRET_888"
	req = httptest.NewRequest(http.MethodPost, "/api/v1/profiles", strings.NewReader(`{
		"name":"nas-file","username":"20260003","provider":"file","secret":"`+fileSecret+`"
	}`))
	req.RemoteAddr = "127.0.0.1:50001"
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on file upsert, got %d: %s", rec.Code, rec.Body.String())
	}
	ref := store.cfg.Profiles["nas-file"].Credential.Reference
	if !strings.HasPrefix(ref, "secrets/") {
		t.Fatal("expected private file")
	}
	data, err := os.ReadFile(filepath.Join(baseDir, ref))
	if err != nil || string(data) != fileSecret {
		t.Fatalf("expected restricted file secret, got err=%v", err)
	}

	// 3. Reject path traversal in file reference
	req = httptest.NewRequest(http.MethodPost, "/api/v1/profiles", strings.NewReader(`{
		"name":"evil","username":"20260004","provider":"file","reference":"../outside.secret","secret":"abc"
	}`))
	req.RemoteAddr = "127.0.0.1:50001"
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on path traversal, got %d", rec.Code)
	}
}

func TestNetworkScan(t *testing.T) {
	gw := &fakeGateway{
		status: ipgw.Status{Network: ipgw.NetworkReachable, Session: ipgw.SessionOnline, Username: "20260001"},
	}
	srv, err := NewServer(Options{
		ListenAddr: "127.0.0.1:8765",
		Gateway:    gw,
		Store:      newFakeStore(),
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/network/scan", strings.NewReader(`{"scope":"all"}`))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on network scan, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "10.0.0.2") {
		t.Fatalf("expected scanned interface IP in response: %s", rec.Body.String())
	}
}
