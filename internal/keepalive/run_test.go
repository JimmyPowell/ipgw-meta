package keepalive

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

type loginFunc func(context.Context, app.LoginOptions) (ipgw.LoginResult, error)

func (f loginFunc) Login(ctx context.Context, opts app.LoginOptions) (ipgw.LoginResult, error) {
	return f(ctx, opts)
}

func testTarget(t *testing.T) (Target, *config.Store) {
	t.Helper()
	store := &config.Store{Path: filepath.Join(t.TempDir(), "settings", "config.yaml")}
	cfg := config.Default()
	cfg.DefaultProfile = "a"
	cfg.Profiles["a"] = config.Profile{Username: "student", Credential: config.CredentialRef{Provider: config.ProviderEnv, Reference: "LOCAL_REF"}, Network: config.Network{BindIP: "192.0.2.10"}, Switch: config.SwitchLogoutCurrent}
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	target, err := Resolve(store, "", "")
	if err != nil {
		t.Fatal(err)
	}
	return target, store
}

func TestForegroundBackoffAndRecovery(t *testing.T) {
	target, store := testTarget(t)
	calls := 0
	gw := loginFunc(func(ctx context.Context, opts app.LoginOptions) (ipgw.LoginResult, error) {
		calls++
		if opts.SwitchPolicy != app.SwitchForceRefuse || opts.BindIP != "192.0.2.10" || opts.BindPolicy != app.BindExplicitIP || opts.ExpectedUsername != "student" || opts.Method != ipgw.AuthMethodKey || opts.Credentials == nil || opts.Profile != "a" {
			t.Fatal("incorrect target")
		}
		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("missing round timeout")
		}
		switch calls {
		case 6, 7:
			result := ipgw.LoginResult{Outcome: ipgw.LoginAlreadyOnline, Status: ipgw.Status{Session: ipgw.SessionOnline, Username: "student"}}
			if calls == 6 {
				result.Outcome = ipgw.LoginLoggedIn
			}
			return result, nil
		case 8:
			return ipgw.LoginResult{}, context.DeadlineExceeded
		case 9:
			return ipgw.LoginResult{}, &ipgw.Error{Code: ipgw.CodeSessionConflict}
		}
		return ipgw.LoginResult{}, &ipgw.Error{Code: ipgw.CodeNetwork, Retryable: true}
	})
	var delays []int
	var states []string
	err := target.loop(t.Context(), store, gw, ipgw.AuthMethodKey, time.Minute, func(e Event) { states = append(states, e.State) }, func(_ context.Context, d time.Duration) error {
		delays = append(delays, int(d/time.Second))
		if len(delays) > 8 {
			t.Fatal("unexpected retry")
		}
		return nil
	})
	if ipgw.CodeOf(err) != ipgw.CodeSessionConflict || !slices.Equal(delays, []int{60, 120, 240, 300, 300, 60, 60, 60}) || !slices.Equal(states, []string{"starting", "backoff", "backoff", "backoff", "backoff", "reconnected", "online", "backoff", "stopped"}) {
		t.Fatal(err, delays, states)
	}
}

func TestForegroundFatalAndDrift(t *testing.T) {
	target, store := testTarget(t)
	noWait := func(context.Context, time.Duration) error { t.Fatal("unexpected retry"); return nil }
	for _, code := range []ipgw.ErrorCode{ipgw.CodeNetwork, ipgw.CodeAuthentication, ipgw.CodeInteractionRequired, ipgw.CodeProtocolChanged, ipgw.CodeConfig, ipgw.CodeSessionConflict} {
		gw := loginFunc(func(context.Context, app.LoginOptions) (ipgw.LoginResult, error) {
			return ipgw.LoginResult{}, &ipgw.Error{Code: code, Retryable: code != ipgw.CodeNetwork}
		})
		if err := target.loop(t.Context(), store, gw, ipgw.AuthMethodPassword, time.Minute, nil, noWait); ipgw.CodeOf(err) != code {
			t.Fatal(err)
		}
	}
	if err := store.Update(func(c *config.Config) error {
		p := c.Profiles["a"]
		p.Username = "changed"
		c.Profiles["a"] = p
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := target.loop(t.Context(), store, nil, ipgw.AuthMethodPassword, time.Minute, nil, noWait); ipgw.CodeOf(err) != ipgw.CodeConfig {
		t.Fatal(err)
	}
}

func TestForegroundCancellation(t *testing.T) {
	target, store := testTarget(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	gw := loginFunc(func(round context.Context, opts app.LoginOptions) (ipgw.LoginResult, error) {
		cancel()
		<-round.Done()
		return ipgw.LoginResult{}, round.Err()
	})
	if err := target.loop(ctx, store, gw, ipgw.AuthMethodPassword, time.Minute, nil, sleep); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := sleep(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestForegroundPinnedProfileAndEffectiveBinding(t *testing.T) {
	_, store := testTarget(t)
	target, err := Resolve(store, "", "192.0.2.8")
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Update(func(cfg *config.Config) error {
		p := cfg.Profiles["a"]
		p.Network.BindIP = "192.0.2.12"
		cfg.Profiles["a"] = p
		p.Username = "other"
		cfg.Profiles["b"] = p
		cfg.DefaultProfile = "b"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	calls := 0
	gw := loginFunc(func(_ context.Context, opts app.LoginOptions) (ipgw.LoginResult, error) {
		calls++
		if calls != 1 || opts.Profile != "a" || opts.ExpectedUsername != "student" || opts.BindIP != "192.0.2.8" {
			t.Fatal("changed target or made extra call")
		}
		return ipgw.LoginResult{Outcome: ipgw.LoginAlreadyOnline, Status: ipgw.Status{Session: ipgw.SessionOnline, Username: "student"}}, nil
	})
	err = target.loop(t.Context(), store, gw, ipgw.AuthMethodPassword, time.Minute, nil, func(context.Context, time.Duration) error {
		return store.Update(func(cfg *config.Config) error {
			p := cfg.Profiles["a"]
			p.Credential.Reference = "REPLACEMENT_REF"
			cfg.Profiles["a"] = p
			return nil
		})
	})
	if calls != 1 || ipgw.CodeOf(err) != ipgw.CodeConfig {
		t.Fatal("credential reference drift not stopped", err)
	}
}

func TestForegroundInternalErrorsHaveFixedMessages(t *testing.T) {
	target, store := testTarget(t)
	err := target.Run(t.Context(), store, nil, ipgw.AuthMethodPassword, time.Second, nil)
	if !ipgw.IsCode(err, ipgw.CodeInvalidArgument) || err.Error() != "invalid keepalive method or interval" {
		t.Fatal("invalid interval", err)
	}
	for _, tc := range []struct {
		status  ipgw.Status
		code    ipgw.ErrorCode
		message string
	}{
		{ipgw.Status{}, ipgw.CodeAuthentication, "keepalive did not confirm an online session"},
		{ipgw.Status{Session: ipgw.SessionOnline, Username: "other"}, ipgw.CodeSessionConflict, "keepalive found a different online account"},
	} {
		gw := loginFunc(func(context.Context, app.LoginOptions) (ipgw.LoginResult, error) {
			return ipgw.LoginResult{Outcome: ipgw.LoginAlreadyOnline, Status: tc.status}, nil
		})
		err := target.loop(t.Context(), store, gw, ipgw.AuthMethodKey, time.Minute, nil, nil)
		if !ipgw.IsCode(err, tc.code) || err.Error() != tc.message {
			t.Fatal("unexpected message", err)
		}
	}
}
