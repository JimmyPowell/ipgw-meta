package webui

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"os"
	"sync/atomic"
	"testing"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

// The injected backend never consults the operating system. Results generated
// here stay within this mock and are never included in failure messages.
type historyKeyring struct {
	config.KeyringBackend
	calls atomic.Int32
	start chan struct{}
	block chan struct{}
}

func (k *historyKeyring) Get(_, _ string) (string, error) {
	if k.calls.Add(1) == 1 && k.start != nil {
		close(k.start)
	}
	if k.block != nil {
		<-k.block
	}
	return rand.Text(), nil
}

type historyLoginSource struct {
	fakeGateway
	d        *sampleDashboard
	opened   atomic.Int32
	accepted atomic.Int32
	manual   chan struct{}
	release  chan struct{}
	failure  error
}

func (g *historyLoginSource) OpenDashboard(ctx context.Context, opts app.DashboardOptions) (app.DashboardSession, error) {
	n := g.opened.Add(1)
	if _, err := opts.Credentials.Credential(ctx, ipgw.CredentialRequest{Username: g.d.user, Purpose: ipgw.CredentialPurposeDashboard}); err != nil {
		// The SDK deliberately does not propagate arbitrary provider errors.
		return nil, &ipgw.Error{Code: ipgw.CodeConfig}
	}
	g.accepted.Add(1)
	if n == 1 && g.manual != nil {
		close(g.manual)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-g.release:
		}
		if g.failure != nil {
			return nil, g.failure
		}
	}
	return g.d, nil
}

func historyDesktopFixture(t *testing.T) (*Server, *fakeStore, *historyLoginSource, historyRequest) {
	t.Helper()
	store := newFakeStore()
	src := store.cfg.Profiles["campus"]
	src.Credential = config.CredentialRef{Provider: config.ProviderKeyring, Reference: "synthetic-history"}
	store.cfg.Profiles["campus"] = src
	g := &historyLoginSource{d: &sampleDashboard{user: src.Username}}
	s := testBillServer(t, privateTestDir(t), store, g)
	kr := &historyKeyring{}
	s.opts.Keyring, s.bg.keyring = kr, kr
	s.bg.desktopKeyring = true
	s.history.interval = time.Nanosecond
	if err := s.bg.declare("campus", src, "password", true); err != nil {
		t.Fatal(err)
	}
	snap, err := s.bg.snapshot("campus", src)
	if err != nil {
		t.Fatal(err)
	}
	x := activeHistory(t, s)
	return s, store, g, historyRequest{Account: x.ID, Profile: "campus", Revision: x.Policy.Revision, Binding: snap.Binding, Consent: true, Auto: true, Hours: 6, Months: map[string]int{"snapshots": 24}}
}

func applyHistoryGrant(t *testing.T, s *Server, r historyRequest, want error) historyAccount {
	t.Helper()
	x := activeHistory(t, s)
	r.Revision = x.Policy.Revision
	if err := s.changeHistory("settings", "test", x, r); !errors.Is(err, want) {
		t.Fatalf("got %v; want %v", err, want)
	}
	return activeHistory(t, s)
}

func TestHistoryKeyringScope(t *testing.T) {
	s, store, g, req := historyDesktopFixture(t)
	src := store.cfg.Profiles["campus"]
	web := testBillServer(t, s.opts.ConfigBaseDir, store, g)
	web.bg.desktopKeyring = false
	web.bg.keyring = &historyKeyring{}
	applyHistoryGrant(t, web, req, errDesktopHistory)
	invalid := req
	invalid.Binding = ""
	applyHistoryGrant(t, s, invalid, errParams)
	invalid.Binding = "stale"
	applyHistoryGrant(t, s, invalid, errHistoryChanged)
	for _, purpose := range []string{"key", "unknown", "password"} {
		if err := s.bg.declare(req.Profile, src, purpose, true); err != nil {
			t.Fatal(err)
		}
		snap, err := s.bg.snapshot(req.Profile, src)
		if err != nil {
			t.Fatal(err)
		}
		req.Binding = snap.Binding
		if purpose != "password" {
			applyHistoryGrant(t, s, req, errParams)
		}
	}
	x := applyHistoryGrant(t, s, req, nil)
	if x.Policy.Scope != historyDesktop || !x.Policy.Auto {
		t.Fatal("desktop authority missing")
	}
	web.scheduleHistory()
	web.history.wg.Wait()
	if p := activeHistory(t, web).Policy; p.Pause != "" || p.Revision != x.Policy.Revision || g.opened.Load() != 0 {
		t.Fatal("web runtime attempted to execute or invalidated a desktop grant")
	}
	applyHistoryGrant(t, web, historyRequest{Action: "schedule", Hours: 4, Profile: "campus", Auto: true, Consent: true}, errDesktopHistory)
	for _, months := range []map[string]int{{"daily": 12}, {"snapshots": 36}, {"snapshots": 0}} {
		applyHistoryGrant(t, web, historyRequest{Action: "storage", Months: months, Consent: true}, errDesktopHistory)
	}
	applyHistoryGrant(t, web, historyRequest{Action: "storage", Months: map[string]int{"snapshots": 12}}, nil)
	s.scheduleHistory()
	s.history.wg.Wait()
	x = activeHistory(t, s)
	if x.Policy.Pause != "" || x.Count != 1 || g.accepted.Load() != 1 {
		t.Fatal("eligible desktop did not complete the first incremental sync")
	}
	if err := s.bg.declare(req.Profile, src, "password", true); err != nil {
		t.Fatal(err)
	}
	web.refreshHistoryAuth()
	if p := activeHistory(t, s).Policy; p.PauseReason != "reauthorize" || p.Next != 0 || p.WakeRetry {
		t.Fatal("non-executor failed to report a changed credential generation")
	}
	applyHistoryGrant(t, s, req, errHistoryChanged)
	if x := applyHistoryGrant(t, web, historyRequest{Action: "schedule", Hours: 6}, nil); x.Policy.Auto || x.Policy.Scope != "" || x.Count != 1 {
		t.Fatal("stop-only action lost history or retained authorization")
	}
}

func TestHistoryKeyringOneWakePerPause(t *testing.T) {
	s, store, g, req := historyDesktopFixture(t)
	blocked := func(s *Server) *historyKeyring {
		k := &historyKeyring{block: make(chan struct{})}
		t.Cleanup(func() { close(k.block) })
		s.bg.keyring = k
		s.bg.readTimeout = 25 * time.Millisecond
		return k
	}
	first := blocked(s)
	applyHistoryGrant(t, s, req, nil)
	s.scheduleHistory()
	s.history.wg.Wait()
	x := activeHistory(t, s)
	if x.Policy.PauseReason != "keyring_temporary" || !x.Policy.WakeRetry || x.Policy.Next != 0 || first.calls.Load() != 1 {
		t.Fatalf("temporary keyring failure did not pause (%s)", x.Policy.PauseReason)
	}
	after := testBillServer(t, s.opts.ConfigBaseDir, store, g)
	after.bg.desktopKeyring = true
	next := blocked(after)
	after.scheduleHistory()
	if next.calls.Load() != 0 {
		t.Fatal("startup is not a wake event")
	}
	after.wakeHistory()
	after.history.wg.Wait()
	x = activeHistory(t, after)
	if x.Policy.PauseReason != "keyring_temporary" || x.Policy.WakeRetry || next.calls.Load() != 1 {
		t.Fatal("wake was not consumed persistently")
	}
	last := testBillServer(t, s.opts.ConfigBaseDir, store, g)
	last.bg.desktopKeyring = true
	last.bg.keyring = &historyKeyring{}
	last.wakeHistory()
	last.history.wg.Wait()
	if g.opened.Load() != 2 {
		t.Fatal("extra wake after restart")
	}
	req.Action = "schedule"
	applyHistoryGrant(t, last, req, nil)
	last.scheduleHistory()
	last.history.wg.Wait()
	if p := activeHistory(t, last).Policy; p.Pause != "" || p.Next == 0 || g.accepted.Load() != 1 {
		t.Fatal("manual retry failed")
	}
}

func TestHistoryAuthorizationWhileReading(t *testing.T) {
	for _, change := range []string{"disable", "replace", "lease", "stop"} {
		t.Run(change, func(t *testing.T) {
			s, store, g, req := historyDesktopFixture(t)
			k := &historyKeyring{block: make(chan struct{}), start: make(chan struct{})}
			s.bg.keyring = k
			s.bg.readTimeout = 10 * time.Second
			applyHistoryGrant(t, s, req, nil)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			s.history.parent = ctx
			s.scheduleHistory()
			select {
			case <-k.start:
			case <-time.After(3 * time.Second):
				t.Fatal("not reading")
			}
			switch change {
			case "disable":
				web := testBillServer(t, s.opts.ConfigBaseDir, store, g)
				applyHistoryGrant(t, web, historyRequest{Action: "schedule", Hours: 6}, nil)
			case "replace":
				if err := s.bg.declare(req.Profile, store.cfg.Profiles[req.Profile], "password", true); err != nil {
					t.Fatal(err)
				}
			case "lease":
				if err := s.historyTx(true, func(tx *sql.Tx) error {
					_, err := tx.Exec("UPDATE vault.jobs SET until_ms=0 WHERE a=?", req.Account)
					return err
				}); err != nil {
					t.Fatal(err)
				}
			case "stop":
				cancel()
				done := make(chan struct{})
				go func() { s.history.wg.Wait(); close(done) }()
				select {
				case <-done:
				case <-time.After(2 * time.Second):
					t.Fatal("shutdown blocked by native reader")
				}
			}
			close(k.block)
			s.history.wg.Wait()
			if g.accepted.Load() != 0 || activeHistory(t, s).Count != 0 {
				t.Fatal("stale credential reached authentication or wrote data")
			}
		})
	}
}

type historyLimit struct{}

func (historyLimit) Error() string             { return "rate limited" }
func (historyLimit) RetryAfter() time.Duration { return 2 * time.Hour }

func TestHistoryInitialGrantWhilePulling(t *testing.T) {
	for _, outcome := range []string{"done", "other_window", "backfill", "throttled", "rejected", "disable", "remove"} {
		t.Run(outcome, func(t *testing.T) {
			s, _, g, grant := historyDesktopFixture(t)
			g.manual, g.release = make(chan struct{}), make(chan struct{})
			switch outcome {
			case "throttled":
				g.failure = historyLimit{}
			case "rejected":
				g.failure = &ipgw.Error{Code: ipgw.CodeAuthentication, Details: ipgw.ErrorDetails{HelpID: ipgw.HelpIDCASCredentials}}
			}
			x := activeHistory(t, s)
			for n, win := range []string{"test", "other"} {
				day := localDay(time.Now().AddDate(0, 0, -n-1))
				rows := historyRows([]ipgw.DailyTraffic{{Date: day, TrafficBytes: 42}})
				if err := s.saveRows(x.ID, x.Policy.Revision, win, rows, false); err != nil {
					t.Fatal(err)
				}
			}
			req := historyRequest{Account: x.ID, Revision: x.Policy.Revision, Profile: "campus", Consent: true, Full: true, Filter: historyFilter{Kind: "usage"}}
			window := "test"
			if outcome == "other_window" {
				window = "other"
			}
			if _, err := s.startHistory(x, req, window, false); err != nil {
				t.Fatal(err)
			}
			select {
			case <-g.manual:
			case <-time.After(3 * time.Second):
				t.Fatal("manual query did not start")
			}
			grant.Months = map[string]int{"usage": 0, "daily": 12}
			grant.BackfillOnce = outcome == "backfill" || outcome == "disable" || outcome == "remove"
			x = applyHistoryGrant(t, s, grant, nil)
			s.kickHistory(x.ID)
			if !x.Policy.WaitingManual || x.Count != 1 || g.opened.Load() != 1 {
				t.Fatal("expected a single in-flight manual task and only the current window's staged data")
			}
			switch outcome {
			case "disable":
				applyHistoryGrant(t, s, historyRequest{Action: "schedule", Hours: 6}, nil)
			case "remove":
				applyHistoryGrant(t, s, historyRequest{Action: "storage", Months: map[string]int{}}, nil)
			}
			close(g.release)
			s.history.wg.Wait()
			x = activeHistory(t, s)
			if x.Policy.WaitingManual {
				t.Fatal("pending state not cleared")
			}
			switch outcome {
			case "backfill":
				if x.Policy.Backfill != "" || !s.historyJobs("test")[x.ID].Backfill || g.opened.Load() != 2 {
					t.Fatal("manual pull should be followed by a single backfill login")
				}
			case "done", "other_window":
				if x.Count != 29 || g.opened.Load() != 2 || x.Policy.Next <= time.Now().Unix() {
					t.Fatal("expected one follow-up incremental sync", x.Count, g.opened.Load())
				}
			case "throttled":
				if g.opened.Load() != 1 || x.Policy.Next < time.Now().Add(time.Hour).Unix() {
					t.Fatal("throttle did not defer sync")
				}
			case "rejected":
				if g.opened.Load() != 1 || x.Policy.PauseReason != "credentials_rejected" || x.Policy.WakeRetry {
					t.Fatal("automatic query followed a rejected manual login")
				}
				grant.Action = "schedule"
				applyHistoryGrant(t, s, grant, nil)
				s.kickHistory(x.ID)
				s.history.wg.Wait()
				if g.opened.Load() != 2 || activeHistory(t, s).Policy.Pause != "" {
					t.Fatal("explicit retry did not accept current rejection generation")
				}
			case "disable":
				if x.Count != 29 || x.Policy.Auto || g.opened.Load() != 1 {
					t.Fatal("stopping sync interrupted the manual task", x.Count)
				}
			case "remove":
				if x.Count != 0 || x.Policy.Auto || g.opened.Load() != 1 {
					t.Fatal("stale write after disabling storage")
				}
			}
		})
	}
}

func TestHistoryNewAndLegacyConsent(t *testing.T) {
	store := newFakeStore()
	s := testBillServer(t, privateTestDir(t), store, &fakeGateway{})
	src := store.cfg.Profiles["campus"]
	snap, err := s.bg.snapshot("campus", src)
	if err != nil {
		t.Fatal(err)
	}
	req := historyRequest{Auto: true, Consent: true, Profile: "campus", Binding: snap.Binding, Hours: 6, Months: map[string]int{"daily": 12}}
	applyHistoryGrant(t, s, req, errParams)
	req.Binding = ""
	applyHistoryGrant(t, s, req, nil)
	req.Action, req.Binding, req.Hours = "schedule", snap.Binding, 12
	applyHistoryGrant(t, s, req, nil)
	if err := s.bg.declare(req.Profile, src, "key", true); err != nil {
		t.Fatal(err)
	}
	s.refreshHistoryAuth()
	x := activeHistory(t, s)
	if x.Policy.PauseReason != "reauthorize" {
		t.Fatal("purpose change ignored")
	}
	req.Binding = ""
	applyHistoryGrant(t, s, req, errParams)
}

func TestHistoryOtherProcessPrivatePull(t *testing.T) {
	s, store, g, grant := historyDesktopFixture(t)
	other := testBillServer(t, s.opts.ConfigBaseDir, store, g)
	other.bg.desktopKeyring = true
	other.bg.keyring = &historyKeyring{}
	g.manual, g.release = make(chan struct{}), make(chan struct{})
	x := activeHistory(t, s)
	req := historyRequest{Revision: x.Policy.Revision, Consent: true, Profile: "campus", Filter: historyFilter{Kind: "snapshots"}}
	if _, e := s.startHistory(x, req, "test", false); e != nil {
		t.Fatal(e)
	}
	defer func() {
		select {
		case <-g.release:
		default:
			close(g.release)
		}
		s.history.wg.Wait()
	}()
	select {
	case <-g.manual:
	case <-time.After(3 * time.Second):
		t.Fatal("manual pull missing")
	}
	if _, e := os.Stat(s.historyPath()); !os.IsNotExist(e) {
		t.Fatal("private pull created history database")
	}
	y := applyHistoryGrant(t, other, grant, nil)
	other.kickHistory(y.ID)
	if !y.Policy.WaitingManual || g.opened.Load() != 1 {
		t.Fatal("other service did not wait for private pull")
	}
	close(g.release)
	s.history.wg.Wait()
	mine, e := s.historyAccounts("test")
	if e != nil || mine[x.ID].Recent == nil || activeHistory(t, other).Count != 0 {
		t.Fatal("foreign policy adopted or discarded private results")
	}
	other.kickHistory(y.ID)
	other.history.wg.Wait()
	if g.opened.Load() != 2 || activeHistory(t, other).Count != 1 {
		t.Fatal("expected follow-up incremental after foreign manual task")
	}
}

func TestHistoryLegacyConsentOnlyAtUpgrade(t *testing.T) {
	store := newFakeStore()
	s := testBillServer(t, privateTestDir(t), store, &historyLoginSource{})
	if _, e := os.Stat(s.historyPath()); !os.IsNotExist(e) {
		t.Fatal("startup created history database")
	}
	src := store.cfg.Profiles["campus"]
	x := activeHistory(t, s)
	p := x.Policy
	p.User, p.Profile, p.Binding, p.Auto = x.User, "campus", sourceBinding("campus", src), true
	p.Months["snapshots"] = 12
	restore := func() {
		if e := s.historyTx(true, func(tx *sql.Tx) error { return savePolicy(tx, x.ID, p) }); e != nil {
			t.Fatal(e)
		}
	}
	restore()
	s.migrateHistoryAuthority()
	if q := activeHistory(t, s).Policy; q.authority == "" || q.Pause != "" {
		t.Fatal("missing initial legacy migration")
	}
	restore()
	other := testBillServer(t, s.opts.ConfigBaseDir, store, &historyLoginSource{})
	other.reconcileHistory()
	if q := activeHistory(t, other).Policy; q.authority != "" || q.PauseReason != "reauthorize" {
		t.Fatal("accepted restored legacy policy")
	}
}

func TestBackfillCanceledDuringAuthentication(t *testing.T) {
	s, _, g, req := historyDesktopFixture(t)
	req.Months = map[string]int{"usage": 0}
	req.BackfillOnce = true
	g.manual, g.release = make(chan struct{}), make(chan struct{})
	x := applyHistoryGrant(t, s, req, nil)
	s.kickHistory(x.ID)
	select {
	case <-g.manual:
	case <-time.After(4 * time.Second):
		t.Fatal("did not start")
	}
	s.stopHistory(x.ID)
	close(g.release)
	s.history.wg.Wait()
	latest := activeHistory(t, s)
	if latest.Policy.Backfill != "incomplete" || len(s.history.backfills) > 0 {
		t.Fatal("cancellation must consume intent")
	}
	s.kickHistory(x.ID)
	s.history.wg.Wait()
	if s.historyJobs("test")[x.ID].Backfill {
		t.Fatal("canceled intent replayed")
	}
}
