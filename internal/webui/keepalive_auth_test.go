package webui

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
	"github.com/UnbalancedCat/ipgw-meta/internal/keepalive"
	"github.com/UnbalancedCat/ipgw-meta/internal/switchguard"
)

type reconnectKeyring struct {
	memoryKeyring
	calls atomic.Int32
	err   error
}

func (k *reconnectKeyring) Get(_, _ string) (string, error) {
	k.calls.Add(1)
	if k.err != nil {
		return "", k.err
	}
	return rand.Text(), nil
}

func reconnectFixture(t *testing.T, dir string, store *fakeStore, gw *fakeGateway, k *reconnectKeyring) *Server {
	t.Helper()
	s, err := NewServer(Options{ConfigBaseDir: dir, Store: store, Gateway: gw, Keyring: k})
	if err != nil {
		t.Fatal(err)
	}
	s.bg.desktopKeyring = true
	return s
}

func reconnectKeyringStore() *fakeStore {
	store := newFakeStore()
	profile := store.cfg.Profiles["campus"]
	profile.Credential = config.CredentialRef{Provider: config.ProviderKeyring, Reference: "synthetic"}
	store.cfg.Profiles["campus"] = profile
	return store
}

func TestKeepAliveConsentAndRestore(t *testing.T) {
	dir := privateTestDir(t)
	store := reconnectKeyringStore()
	source := store.cfg.Profiles["campus"]
	k := &reconnectKeyring{}
	r := KeepAliveRule{ID: "legacy", Enabled: true, IntervalSeconds: 45}
	if err := NewStateStore(dir).SetKeepAliveRules([]KeepAliveRule{r}); err != nil {
		t.Fatal(err)
	}
	gw := &fakeGateway{status: ipgw.Status{Session: ipgw.SessionOnline, Username: source.Username}}
	s := reconnectFixture(t, dir, store, gw, k)
	m := s.keepAlive
	w := m.workers[r.ID]
	if wait := m.runRuleOnce(t.Context(), w, w.rule); wait == 0 || k.calls.Load() != 0 {
		t.Fatal("enabled local rule not migrated without a read")
	}
	if err := m.bg.declare("campus", source, "password", false); err != nil {
		t.Fatal(err)
	}
	proof, err := m.bg.snapshot("campus", source)
	if err != nil {
		t.Fatal(err)
	}
	if !m.refreshAuth() || m.Snapshot().Rules[0].PauseReason != "reauthorize" {
		t.Fatal("purpose change must require confirmation")
	}
	// The old probe may finish after refreshAuth cancelled it. It must not
	// override the pause or retain the lock needed by subsequent requests.
	if m.recordRuleFailure(t.Context(), time.Now(), w, w.rule, context.Canceled) != 0 || !m.mu.TryLock() {
		t.Fatal("late failure blocked an authorization update")
	}
	m.mu.Unlock()
	if m.Snapshot().Rules[0].PauseReason != "reauthorize" {
		t.Fatal("late failure overwrote a credential pause")
	}
	confirm := func(token string, want int) {
		t.Helper()
		data, err := json.Marshal(struct {
			KeepAliveRule
			Authorize bool   `json:"authorize"`
			Binding   string `json:"binding"`
		}{r, true, token})
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/keepalive/rules", bytes.NewReader(data))
		s.Handler().ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("unexpected consent HTTP status %d", rec.Code)
		}
	}
	confirm("stale", 400)
	confirm(proof.Binding, 200)
	if m.Snapshot().Rules[0].PauseReason != "" {
		t.Fatal("explicit confirmation did not resume")
	}
	r.IntervalSeconds++
	if got, err := m.UpsertRule(r); err != nil || got.Rules[0].PauseReason != "" {
		t.Fatal("interval changed authority", err)
	}
	if got, err := m.RestoreRule(r); err != nil || got.Rules[0].PauseReason != "" {
		t.Fatal("identical local consent lost", err)
	}
	duplicate := r
	duplicate.ID = "copy"
	if got, err := m.RestoreRule(duplicate); err != nil || got.Rules[1].PauseReason != "reauthorize" {
		t.Fatal("backup granted a new rule", err)
	}
	r.BindIP = "192.0.2.13"
	if got, err := m.UpsertRule(r); err != nil || got.Rules[0].PauseReason != "reauthorize" {
		t.Fatal("exit changed without confirmation", err)
	}
	confirm(proof.Binding, 200)
	store.cfg.Profiles["other"] = source
	store.cfg.DefaultProfile = "other"
	if !m.refreshAuth() || m.Snapshot().Rules[0].PauseReason != "reauthorize" {
		t.Fatal("default replacement must pause")
	}
	store.cfg.DefaultProfile = "campus"
	m = reconnectFixture(t, dir, store, gw, k).keepAlive
	if m.Snapshot().Rules[0].PauseReason != "reauthorize" {
		t.Fatal("restart must not accept a changed target")
	}
	if err := m.bg.declare("campus", source, "key", true); err != nil {
		t.Fatal(err)
	}
	declared, _ := m.bg.snapshot("campus", source)
	if _, err := m.saveRule(r, authorizeRule, declared.Binding); !errors.Is(err, errAuthorizationChanged) {
		t.Fatal("key treated as CAS password")
	}
	delete(store.cfg.Profiles, "campus")
	w = m.workers[r.ID]
	if m.runRuleOnce(t.Context(), w, w.rule) != 0 || m.Snapshot().OnlineCount != 0 || k.calls.Load() != 0 {
		t.Fatal("missing target treated as online")
	}
}

func TestKeepAliveSwitchPreflight(t *testing.T) {
	ip := netip.MustParseAddr("192.0.2.10")
	for _, tc := range []struct {
		name          string
		reads, logins int
		success       bool
	}{
		{"same user", 0, 0, true},
		{"switch disabled", 0, 0, false},
		{"legacy keyring", 0, 0, false},
		{"unknown session", 0, 0, false},
		{"missing IP", 0, 0, false},
		{"read failed", 1, 0, false},
		{"user changed", 1, 1, false},
		{"IP changed", 1, 1, false},
		{"source changed", 1, 1, false},
		{"new session after offline", 0, 1, false},
		{"revoked after guard", 1, 1, false},
		{"rejected after guard", 1, 1, false},
		{"confirmed", 1, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := reconnectKeyringStore()
			src := store.cfg.Profiles["campus"]
			k := &reconnectKeyring{}
			gw := &fakeGateway{status: ipgw.Status{Session: ipgw.SessionOnline, Username: "existing-user", OnlineIP: ip}}
			s := reconnectFixture(t, privateTestDir(t), store, gw, k)
			m := s.keepAlive
			if err := m.bg.declare("campus", src, "password", false); err != nil {
				t.Fatal(err)
			}
			switch tc.name {
			case "same user":
				gw.status.Username = src.Username
			case "legacy keyring":
				m.bg.desktopKeyring = false
			case "unknown session":
				gw.status = ipgw.Status{Session: ipgw.SessionUnknown}
			case "missing IP":
				gw.status.OnlineIP = netip.Addr{}
			case "read failed":
				k.err = errors.New("synthetic native failure")
			case "new session after offline":
				gw.status = ipgw.Status{Session: ipgw.SessionOffline}
			}
			r := KeepAliveRule{ID: "default", Profile: "campus", Enabled: true, AutoSwitch: tc.name != "switch disabled"}
			if _, err := m.UpsertRule(r); err != nil {
				t.Fatal(err)
			}
			gw.onLogin = func(ctx context.Context, opts app.LoginOptions) (ipgw.LoginResult, error) {
				name, addr := "existing-user", ip
				switch tc.name {
				case "user changed":
					name = "another-user"
				case "IP changed":
					addr = netip.MustParseAddr("192.0.2.11")
				case "source changed":
					delete(store.cfg.Profiles, "campus")
				}
				if err := switchguard.BeforeLogout(ctx, name, addr); err != nil {
					return ipgw.LoginResult{}, err
				}
				if tc.name == "revoked after guard" || tc.name == "rejected after guard" {
					if tc.name == "revoked after guard" {
						delete(store.cfg.Profiles, "campus")
					} else {
						rejection := &ipgw.Error{Code: ipgw.CodeAuthentication}
						rejection.Details.HelpID = ipgw.HelpIDCASCredentials
						m.bg.recordFailure("campus", src, rejection)
					}
					cred, err := opts.Credentials.Credential(ctx, ipgw.CredentialRequest{Username: src.Username, Purpose: ipgw.CredentialPurposeLogin})
					if err == nil || cred.Password != "" {
						t.Fatal("stale prefetch reused")
					}
					return ipgw.LoginResult{}, &ipgw.Error{Code: ipgw.CodeConfig}
				}
				if !tc.success {
					t.Fatal("unverified switch reached logout")
				}
				if _, err := opts.Credentials.Credential(ctx, ipgw.CredentialRequest{Username: src.Username, Purpose: ipgw.CredentialPurposeLogin}); err != nil {
					t.Fatal(err)
				}
				return ipgw.LoginResult{Status: ipgw.Status{Session: ipgw.SessionOnline, Username: src.Username}}, nil
			}
			w := m.workers[r.ID]
			m.runRuleOnce(t.Context(), w, w.rule)
			if pause := m.Snapshot().Rules[0].PauseReason; tc.name == "revoked after guard" && pause != "reauthorize" || tc.name == "rejected after guard" && pause != "credentials_rejected" {
				t.Fatal("lost prefetch failure", pause)
			}
			if gw.loginCalls != tc.logins || int(k.calls.Load()) != tc.reads || (m.Snapshot().OnlineCount == 1) != tc.success {
				t.Fatalf("calls=%d reads=%d state=%v", gw.loginCalls, k.calls.Load(), m.Snapshot().State)
			}
		})
	}
}

func TestKeepAliveCredentialWakeAndRestart(t *testing.T) {
	isolateKeepAliveLocks(t)
	store := reconnectKeyringStore()
	k := &reconnectKeyring{err: errors.New("synthetic unavailable")}
	gw := &fakeGateway{status: ipgw.Status{Session: ipgw.SessionOnline, Username: "previous", OnlineIP: netip.MustParseAddr("192.0.2.3")}}
	dir := privateTestDir(t)
	m := reconnectFixture(t, dir, store, gw, k).keepAlive
	defer func() { m.Stop() }()
	if err := m.bg.declare("campus", store.cfg.Profiles["campus"], "password", false); err != nil {
		t.Fatal(err)
	}
	r := KeepAliveRule{ID: "default", Enabled: true, AutoSwitch: true}
	if _, err := m.UpsertRule(r); err != nil {
		t.Fatal(err)
	}
	m.Start(t.Context())
	wait := func(calls int32, wake bool) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			rs := m.Snapshot().Rules[0]
			if k.calls.Load() == calls && rs.PauseReason == "keyring_temporary" && rs.WakeRetry == wake && rs.NextCheckAt == nil {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("unexpected retry state", k.calls.Load(), m.Snapshot().Rules[0].PauseReason)
	}
	wait(1, true)
	var cli keepalive.Group
	if release, err := cli.Acquire(""); !errors.Is(err, keepalive.ErrBusy) {
		if release != nil {
			release()
		}
		t.Fatal("lost paused reservation")
	}
	m.NotifyNetworkChanged()
	m.TriggerNow("")
	wait(1, true)
	m.wakeCredentials()
	wait(2, false)
	m.Stop()
	m = reconnectFixture(t, dir, store, gw, k).keepAlive
	m.Start(t.Context())
	m.wakeCredentials()
	m.NotifyNetworkChanged()
	m.TriggerNow("")
	wait(2, false)
	m.TriggerNow(r.ID)
	wait(3, true)
}

func TestKeepAliveRejectedSourceRequiresIndividualRetry(t *testing.T) {
	store := reconnectKeyringStore()
	k := &reconnectKeyring{}
	gw := &fakeGateway{status: ipgw.Status{Session: ipgw.SessionOffline}, loginErr: &ipgw.Error{Code: ipgw.CodeAuthentication, Details: ipgw.ErrorDetails{HelpID: ipgw.HelpIDCASCredentials}}}
	m := reconnectFixture(t, privateTestDir(t), store, gw, k).keepAlive
	src := store.cfg.Profiles["campus"]
	if err := m.bg.declare("campus", src, "password", false); err != nil {
		t.Fatal(err)
	}
	for _, r := range []KeepAliveRule{{ID: "default", Enabled: true}, {ID: "other", Enabled: true, BindIP: "192.0.2.8"}} {
		if _, err := m.UpsertRule(r); err != nil {
			t.Fatal(err)
		}
	}
	run := func(id string) { w := m.workers[id]; m.runRuleOnce(t.Context(), w, w.rule) }
	run("default")
	run("other")
	m.NotifyNetworkChanged()
	m.TriggerNow("")
	if gw.loginCalls != 1 || m.Snapshot().AlertCount != 2 {
		t.Fatal("rejection did not suppress same-source retry")
	}
	gw.loginErr = nil
	gw.loginRes = ipgw.LoginResult{Status: ipgw.Status{Session: ipgw.SessionOnline, Username: src.Username}}
	m.TriggerNow("default")
	run("default")
	if gw.loginCalls != 2 || m.Snapshot().OnlineCount != 1 || m.Snapshot().Rules[1].PauseReason != "credentials_rejected" {
		t.Fatal("single retry did not remain isolated")
	}
}

// Hold the worker back until refreshAuth has inspected the queued retry, so
// this ordering is deterministic even under the race detector.
func TestKeepAliveRefreshBetweenSignalAndAttempt(t *testing.T) {
	for _, tc := range []string{"wake", "manual", "revoked", "rejected", "rejected-before-retry", "rejected-before-wake"} {
		t.Run(tc, func(t *testing.T) {
			store := reconnectKeyringStore()
			k := &reconnectKeyring{err: errors.New("temporary")}
			gw := &fakeGateway{status: ipgw.Status{Session: ipgw.SessionOnline, Username: "other", OnlineIP: netip.MustParseAddr("192.0.2.10")}}
			m := reconnectFixture(t, privateTestDir(t), store, gw, k).keepAlive
			src := store.cfg.Profiles["campus"]
			if err := m.bg.declare("campus", src, "password", false); err != nil {
				t.Fatal(err)
			}
			r := KeepAliveRule{ID: "default", Profile: "campus", Enabled: true, AutoSwitch: true}
			if _, err := m.UpsertRule(r); err != nil {
				t.Fatal(err)
			}
			w := m.workers[r.ID]
			m.runRuleOnce(t.Context(), w, w.rule)
			if !w.wakeRetry || k.calls.Load() != 1 {
				t.Fatal("missing initial credential pause")
			}
			// No goroutine consumes wakeCh in this fixture.
			w.active = true
			reject := func() {
				m.bg.recordFailure("campus", src, &ipgw.Error{Code: ipgw.CodeAuthentication, Details: ipgw.ErrorDetails{HelpID: ipgw.HelpIDCASCredentials}})
			}
			if tc == "rejected-before-wake" {
				events, unsubscribe := m.broker.Subscribe()
				defer unsubscribe()
				reject()
				m.wakeCredentials()
				select {
				case ev := <-events:
					if ev.Type != EventKeepAlive || w.pauseReason != "credentials_rejected" || len(w.wakeCh) != 0 {
						t.Fatal("wake failed to publish a stronger pause")
					}
				case <-time.After(time.Second):
					t.Fatal("no wake notification")
				}
				return
			}
			if tc == "rejected-before-retry" {
				reject()
				m.TriggerNow(r.ID)
				if w.pauseReason != "credentials_rejected" || len(w.wakeCh) != 0 {
					t.Fatal("unrelated retry cleared a new rejection")
				}
				return
			}
			if tc == "manual" {
				m.TriggerNow(r.ID)
			} else {
				m.wakeCredentials()
			}
			if len(w.wakeCh) != 1 {
				t.Fatal("no retry signal")
			}
			switch tc {
			case "revoked":
				if err := m.bg.declare("campus", src, "key", true); err != nil {
					t.Fatal(err)
				}
			case "rejected":
				reject()
			}
			m.refreshAuth()
			<-w.wakeCh
			if !isPausedState(w.state) {
				m.runRuleOnce(t.Context(), w, w.rule)
			}
			switch tc {
			case "revoked", "rejected":
				if k.calls.Load() != 1 || w.pauseReason == "" {
					t.Fatal("stale retry overrode a newer pause")
				}
			default:
				if k.calls.Load() != 2 || w.pauseReason != "keyring_temporary" || w.wakeRetry != (tc == "manual") {
					t.Fatal("refresh discarded a queued retry or reset its wake allowance")
				}
			}
		})
	}
}
