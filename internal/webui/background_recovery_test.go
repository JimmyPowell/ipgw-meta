package webui

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"testing"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

const resetURL = "/api/v1/profiles/purpose/reset"

func readRecovery(t *testing.T, s *Server) authRecovery {
	t.Helper()
	res := trendRequest(s, http.MethodGet, "/api/v1/profiles", nil)
	var env struct {
		Data struct {
			Recovery authRecovery `json:"auth_recovery"`
		}
	}
	if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &env) != nil {
		t.Fatal("profiles unavailable")
	}
	return env.Data.Recovery
}

func TestPurposeRecoveryConfirmedAndBound(t *testing.T) {
	dir := privateTestDir(t)
	store := newFakeStore()
	s := testBillServer(t, dir, store, &fakeGateway{})
	src := store.cfg.Profiles["campus"]
	old, err := s.bg.snapshot("campus", src)
	if err != nil || readRecovery(t, s).State != "" {
		t.Fatal("initial ledger")
	}
	damage := func(body string) {
		t.Helper()
		if err := os.WriteFile(s.bg.path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	post := func(server *Server, rev string, confirmed bool) int {
		return trendRequest(server, http.MethodPost, resetURL, map[string]any{"revision": rev, "confirm": confirmed}).Code
	}
	if post(s, "", true) != 400 || post(s, "stale", true) != 409 {
		t.Fatal("healthy ledger reset")
	}
	damage(`{"version":2}`)
	if r := readRecovery(t, s); r.State != "unavailable" || r.Revision != "" {
		t.Fatal("offered downgrade")
	}
	damage("{}")
	r := readRecovery(t, s)
	if r.State != "corrupt" || r.Revision == "" || post(s, r.Revision, false) != 400 {
		t.Fatal("missing confirmation")
	}
	damage("")
	if post(s, r.Revision, true) != 409 || readRecovery(t, s).State != "corrupt" {
		t.Fatal("stale damage accepted")
	}
	if err := os.Remove(s.bg.path); err != nil {
		t.Fatal(err)
	}
	second := testBillServer(t, dir, store, &fakeGateway{})
	missing := readRecovery(t, second)
	if missing.State != "missing" || missing.Revision == "" || second.bg.legacy {
		t.Fatal("marker-only state")
	}
	results := make(chan int, 2)
	for _, instance := range []*Server{s, second} {
		go func() { results <- post(instance, missing.Revision, true) }()
	}
	a, b := <-results, <-results
	if !(a == 200 && b == 409 || a == 409 && b == 200) {
		t.Fatalf("concurrent resets %d %d", a, b)
	}
	after := testBillServer(t, dir, store, &fakeGateway{})
	current, err := after.bg.snapshot("campus", src)
	if err != nil || after.bg.legacy || readRecovery(t, s).State != "" || current.Purpose != "unknown" || current.Binding == old.Binding {
		t.Fatal("reset re-granted legacy approval")
	}
	if err := s.bg.declareBound("campus", src, "password", false, old.Binding); !errors.Is(err, errAuthorizationChanged) {
		t.Fatal("old purpose confirmation accepted")
	}
	if err := os.Remove(s.bg.path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(s.bg.path, 0700); err != nil {
		t.Fatal(err)
	}
	if r := readRecovery(t, s); r.State != "unavailable" || r.Revision != "" {
		t.Fatal("offered reset on inaccessible file")
	}
}

func TestPurposeRecoveryPausesBothAndKeepsHistory(t *testing.T) {
	s, store, g, req := historyDesktopFixture(t)
	applyHistoryGrant(t, s, req, nil)
	s.scheduleHistory()
	s.history.wg.Wait()
	if x := activeHistory(t, s); x.Count != 1 {
		t.Fatal("missing fixture")
	}
	r := KeepAliveRule{ID: "default", Profile: "campus", Enabled: true}
	if _, err := s.keepAlive.UpsertRule(r); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.bg.path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	recovery := readRecovery(t, s)
	if trendRequest(s, http.MethodPost, resetURL, map[string]any{"revision": recovery.Revision, "confirm": true}).Code != 200 {
		t.Fatal("reset failed")
	}
	if rule := s.keepAlive.Snapshot().Rules[0]; !rule.Rule.Enabled || rule.PauseReason != "reauthorize" {
		t.Fatal("reconnect not paused")
	}
	s.scheduleHistory()
	s.history.wg.Wait()
	if x := activeHistory(t, s); x.Count != 1 || !x.Policy.Auto || x.Policy.PauseReason != "reauthorize" || x.Policy.Next != 0 || g.opened.Load() != 1 {
		t.Fatal("history policy or rows lost")
	}
	if err := s.bg.declare("campus", store.cfg.Profiles["campus"], "password", false); err != nil {
		t.Fatal(err)
	}
	s.keepAlive.refreshAuth()
	s.refreshHistoryAuth()
	if activeHistory(t, s).Policy.PauseReason != "reauthorize" || s.keepAlive.Snapshot().Rules[0].PauseReason != "reauthorize" {
		t.Fatal("declaration granted new authority")
	}
}

func TestLoginRejectionOnlyForActualStoredSource(t *testing.T) {
	for _, kind := range []string{"stored", "inline", "key", "generic", "rotated", "prompt"} {
		t.Run(kind, func(t *testing.T) {
			store := newFakeStore()
			src := store.cfg.Profiles["campus"]
			if kind == "prompt" {
				src.Credential = config.CredentialRef{Provider: config.ProviderPrompt}
				store.cfg.Profiles["campus"] = src
			}
			g := &fakeGateway{}
			s := testBillServer(t, privateTestDir(t), store, g)
			g.onLogin = func(ctx context.Context, opts app.LoginOptions) (ipgw.LoginResult, error) {
				if kind != "inline" && (opts.ExpectedCredential == nil || *opts.ExpectedCredential != src.Credential) {
					t.Fatal("missing source pin")
				}
				if kind == "rotated" {
					if err := s.bg.declare("campus", src, "password", true); err != nil {
						t.Fatal(err)
					}
				}
				failure := &ipgw.Error{Code: ipgw.CodeAuthentication}
				if kind != "generic" {
					failure.Details.HelpID = ipgw.HelpIDCASCredentials
				}
				return ipgw.LoginResult{}, failure
			}
			req := map[string]string{"method": "password"}
			if kind == "inline" {
				req["password"] = rand.Text()
			}
			if kind == "key" {
				req["method"] = "key"
			}
			trendRequest(s, http.MethodPost, "https://localhost/api/v1/login", req)
			snap, err := s.bg.snapshot("campus", src)
			if err != nil || g.loginCalls != 1 || (snap.Rejected == 1) != (kind == "stored") {
				t.Fatalf("unexpected rejection state, calls=%d", g.loginCalls)
			}
		})
	}
}

func TestKeyringParentDeadlineDoesNotConsumeWake(t *testing.T) {
	for _, busy := range []bool{false, true} {
		b := &backgroundAuth{readSlot: make(chan struct{}, 1), readTimeout: time.Second}
		if busy {
			b.readSlot <- struct{}{}
		}
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
		provider := config.PasswordProviderFunc(func(ctx context.Context, _ string) (string, error) { <-ctx.Done(); return "", ctx.Err() })
		_, err := b.readKeyring(ctx, provider, "synthetic", false)
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) || credentialReason(err) != "" {
			t.Fatal("parent deadline classified as keyring failure")
		}
	}
}
