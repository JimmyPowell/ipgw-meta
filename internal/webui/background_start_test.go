package webui

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
	"github.com/UnbalancedCat/ipgw-meta/internal/keepalive"
)

func TestHistoryAdmissionSlowSetupAndContention(t *testing.T) {
	s, _, g, req := historyDesktopFixture(t)
	defer s.closeHistory()
	s.history.acquire = func(path string) (func(), error) {
		// Simulate slow lock setup before the first OS lock attempt.
		time.Sleep(40 * time.Millisecond)
		return keepalive.TryAcquireAuthentication(path)
	}
	release, err := s.enterHistory(req.Account)
	if err != nil {
		t.Fatalf("uncontended first attempt after slow setup: %v", err)
	}
	defer release()
	s.history.acquire = nil // the next two calls use the production path
	if second, err := s.enterHistory(req.Account); !errors.Is(err, errInProgress) {
		if second != nil {
			second()
		}
		t.Fatalf("expected contention while held, got %v", err)
	}
	release()
	again, err := s.enterHistory(req.Account)
	if err != nil {
		t.Fatalf("lock did not become available: %v", err)
	}
	again()
	if g.opened.Load() != 0 {
		t.Fatal("admission initiated authentication")
	}
}

func TestHistoryStartLockUnavailablePauseAndRetry(t *testing.T) {
	s, _, g, req := historyDesktopFixture(t)
	defer s.closeHistory()
	// A directory at the synthetic lock path prevents admission without
	// depending on whether the test runner is elevated.
	path := s.bg.path + ".pull-" + digest(req.Account)[:24] + ".queue"
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	var attempts int
	s.history.acquire = func(path string) (func(), error) {
		attempts++
		start := time.Now()
		release, err := keepalive.TryAcquireAuthentication(path)
		reason := "ok"
		if errors.Is(err, keepalive.ErrBusy) {
			reason = "busy"
		} else if err != nil {
			reason = "unavailable"
		}
		t.Logf("admission #%d elapsed=%s result=%s", attempts, time.Since(start), reason)
		return release, err
	}
	x := applyHistoryGrant(t, s, req, nil)
	events, unsubscribe := s.broker.Subscribe()
	defer unsubscribe()
	s.kickHistory(x.ID)
	s.history.wg.Wait()
	select {
	case event := <-events:
		if event.Type != "history_changed" {
			t.Fatalf("unexpected first event type %q", event.Type)
		}
	case <-time.After(time.Second):
		t.Fatal("no notification of failed start")
	}
	p := activeHistory(t, s).Policy
	if !p.Auto || p.PauseReason != "lock_unavailable" || p.Next != 0 || p.Pause == "" || p.Revision == x.Policy.Revision ||
		p.recordsRevision() != x.Policy.recordsRevision() || p.authority != x.Policy.authority || p.Binding != x.Policy.Binding ||
		strings.Contains(p.Pause, path) || g.opened.Load() != 0 {
		t.Fatalf("pause: enabled=%v lockFailure=%v revisionChanged=%v generationChanged=%v calls=%d", p.Auto, p.PauseReason == "lock_unavailable", p.Revision != x.Policy.Revision, p.recordsRevision() != x.Policy.recordsRevision(), g.opened.Load())
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	s.scheduleHistory()
	s.history.wg.Wait()
	if g.opened.Load() != 0 {
		t.Fatal("lock error was retried without user action")
	}
	req.Action = "schedule"
	applyHistoryGrant(t, s, req, nil)
	s.kickHistory(x.ID)
	s.history.wg.Wait()
	// As in serveHistory, only a pending admission may be retried.
	if s.history.waiting {
		if g.opened.Load() != 0 {
			t.Fatal("pending retry already opened a session")
		}
		s.retryWaitingHistory()
		s.history.wg.Wait()
	}
	y := activeHistory(t, s)
	if g.opened.Load() != 1 || y.Policy.Pause != "" || y.Count != 1 {
		t.Fatalf("retry: waiting=%v calls=%d paused=%v count=%d", s.history.waiting, g.opened.Load(), y.Policy.Pause != "", y.Count)
	}
}

// Exercise the scheduler's two-second tick synchronously. A probe and the
// actual acquisition can fail independently. Never depend on CPU load.
func TestHistoryAdmissionTick(t *testing.T) {
	for _, tc := range []string{"immediate", "probe-busy", "start-busy", "another-account", "revoked", "canceled", "unavailable"} {
		t.Run(tc, func(t *testing.T) {
			s, store, g, req := historyDesktopFixture(t)
			defer s.closeHistory()
			x := applyHistoryGrant(t, s, req, nil)
			attempts := 0
			s.history.acquire = func(string) (func(), error) {
				attempts++
				if tc == "unavailable" {
					return nil, os.ErrPermission
				}
				if (attempts == 1 && tc == "probe-busy") || (attempts == 2 && tc != "immediate" && tc != "probe-busy") {
					return nil, keepalive.ErrBusy
				}
				return func() {}, nil
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			s.history.parent = ctx
			s.kickHistory(x.ID)
			s.history.wg.Wait()
			if tc == "unavailable" {
				s.retryWaitingHistory()
				s.scheduleHistory()
				s.history.wg.Wait()
				if s.history.waiting || activeHistory(t, s).Policy.PauseReason != "lock_unavailable" || g.opened.Load() != 0 {
					t.Fatal("failed admission did not stay paused")
				}
				return
			}
			if tc == "immediate" {
				if s.history.waiting || g.opened.Load() != 1 {
					t.Fatal("immediate start did not finish once")
				}
			} else if !s.history.waiting || g.opened.Load() != 0 {
				t.Fatalf("expected pending admission: waiting=%v calls=%d attempts=%d", s.history.waiting, g.opened.Load(), attempts)
			}
			want := int32(1)
			switch tc {
			case "another-account":
				// A targeted check for another account must not consume this tick.
				p := store.cfg.Profiles["campus"]
				p.Username = "second-fixture"
				store.cfg.Profiles["second"] = p
				s.kickHistory(accountKey(p.Username))
			case "revoked":
				req.Action = "schedule"
				req.Auto = false
				applyHistoryGrant(t, s, req, nil)
				want = 0
			case "canceled":
				cancel()
				want = 0
			}
			for range 2 {
				s.retryWaitingHistory()
				s.history.wg.Wait()
			}
			if s.history.waiting || g.opened.Load() != want {
				t.Fatalf("after tick: waiting=%v calls=%d want=%d attempts=%d", s.history.waiting, g.opened.Load(), want, attempts)
			}
		})
	}
}

func TestHistoryStartFailureGuards(t *testing.T) {
	for _, tc := range []string{"new-policy", "manual-lease", "generation", "other-executor", "busy"} {
		t.Run(tc, func(t *testing.T) {
			s, _, g, req := historyDesktopFixture(t)
			defer s.closeHistory()
			x := applyHistoryGrant(t, s, req, nil)
			cause := errHistoryLockUnavailable
			switch tc {
			case "new-policy":
				req.Action = "schedule"
				req.Hours++
				applyHistoryGrant(t, s, req, nil)
			case "manual-lease":
				if e := s.historyTx(true, func(tx *sql.Tx) error {
					return claimHistory(tx, historyProgress{Account: x.ID, ID: "manual", State: "running"})
				}); e != nil {
					t.Fatal(e)
				}
			case "generation":
				s.archive.generation.Add(1)
				if _, e := s.startHistory(x, req, "", true); !errors.Is(e, errHistoryChanged) {
					t.Fatal("accepted stale admission")
				}
			case "other-executor":
				s.bg.desktopKeyring = false
			case "busy":
				cause = errHistoryBusy
			}
			before := activeHistory(t, s).Policy
			start := time.Now()
			s.historyStartFailure(x, cause)
			after := activeHistory(t, s).Policy
			if before.Revision != after.Revision || after.Pause != "" || g.opened.Load() != 0 {
				t.Fatal("stale or transient failure replaced the current policy")
			}
			if tc == "busy" {
				if after.Next < start.Add(5*time.Minute).Unix() || after.Failures != 1 {
					t.Fatal("busy storage did not enter backoff")
				}
			} else if before.Next != after.Next {
				t.Fatal("stale start failure rescheduled current sync")
			}
		})
	}
}

func TestHistoryLateGenerationCannotTouchLease(t *testing.T) {
	s, _, _, req := historyDesktopFixture(t)
	defer s.closeHistory()
	x := applyHistoryGrant(t, s, req, nil)
	job := historyProgress{ID: "test", Account: x.ID, State: "running", Automatic: true}
	if err := s.historyTx(true, func(tx *sql.Tx) error { return claimHistory(tx, job) }); err != nil {
		t.Fatal(err)
	}
	s.archive.generation.Add(1)
	if err := s.checkHistory(context.Background(), x, x.Policy.Profile, x.Policy.Binding, job); !errors.Is(err, errHistoryChanged) {
		t.Fatal("renewed obsolete lease")
	}
	s.finishHistory(x, job, nil)
	if s.historyJobs("")[x.ID].ID != job.ID || activeHistory(t, s).Policy.Next != x.Policy.Next {
		t.Fatal("stale completion removed or rescheduled a job")
	}
}

func TestCheckLoginPurposeUsesConfiguredTarget(t *testing.T) {
	store := newFakeStore()
	src := store.cfg.Profiles["campus"]
	store.cfg.Profiles["alt-default"] = src
	other := src
	other.Username = "synthetic-other"
	store.cfg.Profiles["other"] = other
	s := testBillServer(t, privateTestDir(t), store, &fakeGateway{})
	for _, method := range []ipgw.AuthMethod{ipgw.AuthMethodKey, ipgw.AuthMethodPassword} {
		for _, tc := range []struct{ profile, user, wantName, wantError string }{
			{"", src.Username, "campus", ""},
			{"", other.Username, "other", ""},
			{"campus", other.Username, "", "所选配置"},
			{"", "synthetic-missing", "", "没有匹配"},
			{"missing", src.Username, "", "可用的账号配置"},
		} {
			opts := app.LoginOptions{Method: method, ExpectedUsername: tc.user, RequestOptions: app.RequestOptions{Profile: tc.profile}}
			_, err := s.checkLoginPurpose(&opts)
			if tc.wantError == "" {
				if err != nil || opts.Profile != tc.wantName || opts.ExpectedCredential == nil {
					t.Fatal("failed to resolve the same configured source as the login service")
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantError) || opts.Profile != tc.profile || opts.ExpectedCredential != nil {
				t.Fatal("invalid selection fell back to an unrelated profile")
			}
		}
	}
	store.cfg.Profiles["alt"] = other
	opts := app.LoginOptions{Method: ipgw.AuthMethodPassword, ExpectedUsername: other.Username}
	if _, err := s.checkLoginPurpose(&opts); err == nil || !strings.Contains(err.Error(), "多个配置") || opts.ExpectedCredential != nil {
		t.Fatal("ambiguous target must require explicit choice")
	}
}
