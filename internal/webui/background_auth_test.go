package webui

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
	keyring "github.com/zalando/go-keyring"
)

type simulatedVault struct {
	config.KeyringBackend
	reads  atomic.Int32
	result func() (string, error)
}

func (v *simulatedVault) Get(string, string) (string, error) {
	v.reads.Add(1)
	return v.result()
}

func TestSilentReaderCancellationAndClassification(t *testing.T) {
	s := testBillServer(t, privateTestDir(t), newFakeStore(), &fakeGateway{})
	src := config.Profile{Username: "demo", Credential: config.CredentialRef{Provider: config.ProviderKeyring, Reference: "synthetic"}}
	req := ipgw.CredentialRequest{Username: src.Username, Purpose: ipgw.CredentialPurposeDashboard}
	b := s.bg
	b.desktopKeyring = true
	b.readTimeout = 60 * time.Millisecond
	for _, tc := range []struct {
		reason string
		err    error
	}{
		{"keyring_missing", keyring.ErrNotFound}, {"keyring_missing", nil}, {"keyring_denied", os.ErrPermission}, {"keyring_temporary", errors.New("not ready")},
	} {
		b.keyring = &simulatedVault{result: func() (string, error) { return "", tc.err }}
		provider := b.credentials("campus", src, nil)
		_, err := provider.Credential(t.Context(), req)
		if credentialReason(err) != tc.reason || credentialReason(credentialFailure(provider, &ipgw.Error{Code: ipgw.CodeConfig})) != tc.reason {
			t.Fatal(tc.reason)
		}
	}
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	defer once.Do(func() { close(release) })
	slow := &simulatedVault{result: func() (string, error) {
		close(entered)
		<-release
		return rand.Text(), nil
	}}
	b.keyring = slow
	ctx, cancel := context.WithCancel(t.Context())
	results := make(chan error, 1)
	go func() { _, err := b.credentials("campus", src, nil).Credential(ctx, req); results <- err }()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("reader did not start")
	}
	cancel()
	select {
	case err := <-results:
		if !errors.Is(err, context.Canceled) {
			t.Fatal("cancel")
		}
	case <-time.After(time.Second):
		t.Fatal("shutdown blocked by native read")
	}
	c, e := b.credentials("campus", src, nil).Credential(t.Context(), req)
	if credentialReason(e) != "keyring_temporary" || c.Password != "" || slow.reads.Load() != 1 {
		t.Fatal("blocked reads accumulating")
	}
	once.Do(func() { close(release) })
	b.keyring = &simulatedVault{result: func() (string, error) { return rand.Text(), nil }}
	checks := 0
	c, e = b.credentials("campus", src, func() error {
		checks++
		if checks > 1 {
			return errAuthorizationChanged
		}
		return nil
	}).Credential(t.Context(), req)
	if !errors.Is(e, errAuthorizationChanged) || c.Password != "" {
		t.Fatal("authorization changed during native read")
	}
}

func TestLocalPurposeIsolationAndRecovery(t *testing.T) {
	dir := privateTestDir(t)
	store := newFakeStore()
	s := testBillServer(t, dir, store, &fakeGateway{})
	x := store.cfg.Profiles["campus"]
	before, err := s.bg.snapshot("campus", x)
	if err != nil || before.Purpose != "unknown" || !s.bg.legacy {
		t.Fatal("initial purpose", err)
	}
	post := func(binding, purpose string) int {
		r := trendRequest(s, http.MethodPost, "/api/v1/profiles/purpose", map[string]string{"name": "campus", "binding": binding, "purpose": purpose})
		return r.Code
	}
	if code := post(before.Binding, "key"); code != 200 {
		t.Fatal("declare", code)
	}
	if code := post(before.Binding, "password"); code != 409 {
		t.Fatal("stale declaration", code)
	}
	if _, e := os.Stat(s.historyPath()); !os.IsNotExist(e) {
		t.Fatal("declaring a purpose created billing history")
	}
	second := testBillServer(t, dir, store, &fakeGateway{})
	seen, err := second.bg.snapshot("campus", x)
	if err != nil || second.bg.legacy || seen.Purpose != "key" || seen.Binding == before.Binding {
		t.Fatal("new instance lost declaration", err)
	}
	if _, err := second.checkLoginPurpose(&app.LoginOptions{Method: ipgw.AuthMethodPassword}); err == nil {
		t.Fatal("used Key as password")
	}
	if _, err := second.checkLoginPurpose(&app.LoginOptions{Method: ipgw.AuthMethodKey}); err != nil {
		t.Fatal(err)
	}
	if _, err := second.openUIDashboard(t.Context(), dashboardRequest{}); ipgw.CodeOf(err) != ipgw.CodeConfig {
		t.Fatal("Key in self-service")
	}
	if status := post(seen.Binding, "password"); status != 200 {
		t.Fatal(status)
	}
	pass, err := second.bg.snapshot("campus", x)
	if err != nil || pass.Purpose != "password" {
		t.Fatal("redeclare")
	}
	if err := second.bg.declare("campus", x, "password", true); err != nil {
		t.Fatal(err)
	}
	renewed, _ := s.bg.snapshot("campus", x)
	if renewed.Binding == pass.Binding {
		t.Fatal("password rotation did not invalidate authorization")
	}
	updated := x
	updated.Network.BindIP = "192.0.2.5"
	if current, _ := s.bg.snapshot("campus", updated); current != renewed {
		t.Fatal("route override dropped declaration")
	}
	updated.Credential.Reference = "OTHER_REF"
	if current, _ := s.bg.snapshot("campus", updated); current.Purpose != "unknown" {
		t.Fatal("new reference inherited purpose")
	}
	backup := httptest.NewRecorder()
	s.handleSystemBackup(backup, httptest.NewRequest(http.MethodGet, "/", nil))
	for _, field := range []string{"purpose", "binding", "keyring_sync"} {
		if strings.Contains(backup.Body.String(), field) {
			t.Fatal("new authorization metadata in backup", field)
		}
	}
	body, err := os.ReadFile(s.bg.path)
	if err != nil || strings.Contains(string(body), x.Username) || strings.Contains(string(body), x.Credential.Reference) {
		t.Fatal("raw profile data in sidecar")
	}
	if err := os.WriteFile(s.bg.path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	broken := testBillServer(t, dir, store, &fakeGateway{})
	if _, err := broken.bg.snapshot("campus", x); err == nil || broken.bg.legacy {
		t.Fatal("invalid ledger granted consent")
	}
	if err := os.Remove(s.bg.path); err != nil {
		t.Fatal(err)
	}
	lost := testBillServer(t, dir, store, &fakeGateway{})
	if _, err := lost.bg.snapshot("campus", x); err == nil || lost.bg.legacy {
		t.Fatal("lost ledger reused migration")
	}
}

func TestBackgroundSharedRejection(t *testing.T) {
	dir := privateTestDir(t)
	store := newFakeStore()
	first := testBillServer(t, dir, store, &fakeGateway{})
	second := testBillServer(t, dir, store, &fakeGateway{})
	src := store.cfg.Profiles["campus"]
	if err := first.bg.declare("campus", src, "password", false); err != nil {
		t.Fatal(err)
	}
	a, err := second.bg.snapshot("campus", src)
	if err != nil {
		t.Fatal(err)
	}
	errCAS := &ipgw.Error{Code: ipgw.CodeAuthentication}
	first.bg.recordFailure("campus", src, errCAS)
	if v, _ := second.bg.snapshot("campus", src); v != a {
		t.Fatal("generic failure treated as rejected password")
	}
	errCAS.Details.HelpID = ipgw.HelpIDCASCredentials
	first.bg.recordFailure("campus", src, errCAS)
	v, e := second.bg.snapshot("campus", src)
	if e != nil || v.Rejected != a.Rejected+1 || v.Binding != a.Binding {
		t.Fatal("missing rejection", e)
	}
	if _, e := second.openUIDashboard(t.Context(), dashboardRequest{automatic: true}); ipgw.CodeOf(e) != ipgw.CodeConfig {
		t.Fatal("passive request continued after refusal")
	}
	res := trendRequest(second, http.MethodGet, "/api/v1/profiles", nil)
	var out struct {
		Data struct {
			Profiles []listedProfile `json:"profiles"`
		} `json:"data"`
	}
	if json.Unmarshal(res.Body.Bytes(), &out) != nil || len(out.Data.Profiles) != 1 || out.Data.Profiles[0].Purpose != "password" {
		t.Fatal("profile view")
	}
}

func TestAuthStateAcrossWindows(t *testing.T) {
	dir := privateTestDir(t)
	store := newFakeStore()
	a := testBillServer(t, dir, store, &fakeGateway{})
	b := testBillServer(t, dir, store, &fakeGateway{})
	p := store.cfg.Profiles["campus"]
	src, _ := a.bg.snapshot("campus", p)
	var wg sync.WaitGroup
	var applied atomic.Int32
	for _, side := range []*backgroundAuth{a.bg, b.bg} {
		wg.Go(func() {
			if side.declareBound("campus", p, "password", false, src.Binding) == nil {
				applied.Add(1)
			}
		})
	}
	wg.Wait()
	if applied.Load() != 1 {
		t.Fatal("two stale writes accepted")
	}
	release, err := a.bg.acquire(t.Context(), "campus", p, false)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if other, e := b.bg.acquire(ctx, "campus", p, true); e == nil {
		other()
		t.Fatal("cross-instance overlap")
	}
	release()
	other, e := b.bg.acquire(t.Context(), "campus", p, true)
	if e != nil {
		t.Fatal(e)
	}
	other()
}

func TestBackgroundPauseAcrossInstances(t *testing.T) {
	dir, store := privateTestDir(t), newFakeStore()
	rule := KeepAliveRule{ID: "shared", Enabled: true, IntervalSeconds: 45}
	if err := NewStateStore(dir).SetKeepAliveRules([]KeepAliveRule{rule}); err != nil {
		t.Fatal(err)
	}
	owner := testBillServer(t, dir, store, &fakeGateway{})
	second := testBillServer(t, dir, store, &fakeGateway{})
	events, unsubscribe := owner.broker.Subscribe()
	defer unsubscribe()

	clock := make(chan time.Time)
	done := make(chan struct{})
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	go func() { defer close(done); owner.watchAuthChanges(ctx, clock) }()
	defer func() { cancel(); <-done }()
	tick := func() {
		select {
		case clock <- time.Now():
		case <-ctx.Done():
			t.Fatal("watcher did not consume tick")
		}
	}
	tick() // The watcher has taken the initial metadata snapshot.
	if err := second.bg.declare("campus", store.cfg.Profiles["campus"], "key", false); err != nil {
		t.Fatal(err)
	}
	tick()
	for {
		select {
		case event := <-events:
			if event.Type != "history_changed" {
				continue
			}
			if rule := owner.keepAlive.Snapshot().Rules[0]; rule.PauseReason != "reauthorize" || !rule.Rule.Enabled || rule.NextCheckAt != nil {
				t.Fatal("cross-instance edit did not suspend the existing rule")
			}
			return
		case <-ctx.Done():
			t.Fatal("shared purpose change was not published")
		}
	}
}
