package webui

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

type requestOptionsGateway struct {
	fakeGateway
	onStatus      func(context.Context, app.RequestOptions) (ipgw.Status, error)
	logoutOptions []app.RequestOptions
}

func (g *requestOptionsGateway) Status(ctx context.Context, opts app.RequestOptions) (ipgw.Status, error) {
	if g.onStatus != nil {
		return g.onStatus(ctx, opts)
	}
	return g.fakeGateway.Status(ctx, opts)
}

func (g *requestOptionsGateway) Logout(ctx context.Context, opts app.RequestOptions) (ipgw.LogoutResult, error) {
	g.logoutOptions = append(g.logoutOptions, opts)
	return g.fakeGateway.Logout(ctx, opts)
}

func TestHandleLogoutBindPolicy(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want app.RequestOptions
	}{
		{"default route", `{}`, app.RequestOptions{BindPolicy: app.BindDefaultRoute}},
		{"explicit IP", `{"bind_ip":" 192.0.2.5 ","profile":"campus"}`, app.RequestOptions{
			Profile: "campus", BindIP: "192.0.2.5", BindPolicy: app.BindExplicitIP,
		}},
		{"inherit profile", `{"profile":"campus"}`, app.RequestOptions{Profile: "campus", BindPolicy: app.BindInherit}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gw := &requestOptionsGateway{}
			srv, err := NewServer(Options{Gateway: gw, Store: newFakeStore()})
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPost, "/api/v1/logout", strings.NewReader(tc.body))
			rec := httptest.NewRecorder()
			srv.Handler().ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("logout returned HTTP %d", rec.Code)
			}
			if len(gw.logoutOptions) != 1 || gw.logoutOptions[0] != tc.want {
				t.Fatalf("logout options = %+v, want one call with %+v", gw.logoutOptions, tc.want)
			}
		})
	}
}

func TestKeepAliveRunRuleOncePolicies(t *testing.T) {
	for _, tc := range []struct {
		name       string
		bindIP     string
		autoSwitch bool
		wantBind   app.RequestOptions
		wantSwitch app.SwitchPolicyOverride
	}{
		{"default route and refuse switch", "", false,
			app.RequestOptions{Profile: "campus", BindPolicy: app.BindDefaultRoute}, app.SwitchForceRefuse},
		{"explicit IP and switch", " 192.0.2.5 ", true,
			app.RequestOptions{Profile: "campus", BindIP: "192.0.2.5", BindPolicy: app.BindExplicitIP}, app.SwitchForceLogout},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var statusOpts app.RequestOptions
			gw := &requestOptionsGateway{
				onStatus: func(_ context.Context, opts app.RequestOptions) (ipgw.Status, error) {
					statusOpts = opts
					return ipgw.Status{Network: ipgw.NetworkReachable, Session: ipgw.SessionOffline}, nil
				},
			}
			store := newFakeStore()
			profile := store.cfg.Profiles["campus"]
			profile.Network.BindIP = "192.0.2.9"
			profile.Switch = config.SwitchLogoutCurrent
			store.cfg.Profiles["campus"] = profile
			m := NewKeepAliveManager(gw, store, NewEventBroker(10), KeepAliveConfig{
				Enabled: true, Profile: "campus", AutoSwitch: tc.autoSwitch,
			}, nil)
			worker := m.workers["default"]
			rule := worker.rule
			rule.BindIP = tc.bindIP
			m.runRuleOnce(t.Context(), worker, rule)

			if statusOpts != tc.wantBind {
				t.Errorf("status options = %+v, want %+v", statusOpts, tc.wantBind)
			}
			if gw.loginCalls != 1 {
				t.Fatalf("login calls = %d, want 1", gw.loginCalls)
			}
			if opts := gw.lastLoginOpt; opts.RequestOptions != tc.wantBind || opts.SwitchPolicy != tc.wantSwitch {
				t.Errorf("login bind options = %+v, switch policy = %v, want %+v, %v", opts.RequestOptions, opts.SwitchPolicy, tc.wantBind, tc.wantSwitch)
			}
		})
	}
}

func TestKeepAliveRuleMutationCancelsInFlightStatus(t *testing.T) {
	isolateKeepAliveLocks(t)
	for _, action := range []string{"disable", "delete", "edit"} {
		t.Run(action, func(t *testing.T) {
			started := make(chan app.RequestOptions, 2)
			canceled := make(chan error, 2)
			gw := &requestOptionsGateway{
				onStatus: func(ctx context.Context, opts app.RequestOptions) (ipgw.Status, error) {
					select {
					case started <- opts:
					case <-ctx.Done():
					}
					<-ctx.Done()
					select {
					case canceled <- ctx.Err():
					default:
					}
					return ipgw.Status{}, ctx.Err()
				},
			}
			store := newFakeStore()
			store.cfg.Profiles["updated"] = store.cfg.Profiles["campus"]
			m := NewKeepAliveManager(gw, store, NewEventBroker(10), KeepAliveConfig{
				Enabled: true, Profile: "campus",
			}, nil)
			ctx, cancel := context.WithCancel(t.Context())
			m.Start(ctx)
			defer func() {
				cancel()
				m.Stop()
			}()
			select {
			case opts := <-started:
				if opts.Profile != "campus" {
					t.Fatalf("initial status used profile %q", opts.Profile)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("initial status call did not start")
			}

			done := make(chan error, 1)
			go func() {
				if action == "delete" {
					_, err := m.DeleteRule("default")
					done <- err
					return
				}
				_, err := m.UpsertRule(KeepAliveRule{ID: "default", Enabled: action == "edit", Profile: "updated"})
				done <- err
			}()
			timeout := time.After(2 * time.Second)
			select {
			case err := <-canceled:
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("in-flight status ended with %v, want context.Canceled", err)
				}
			case <-timeout:
				t.Fatal("in-flight status call was not promptly canceled")
			}
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-timeout:
				t.Fatal("rule mutation did not finish after canceling status")
			}
			if action == "edit" {
				select {
				case opts := <-started:
					if opts.Profile != "updated" {
						t.Fatalf("replacement status used profile %q", opts.Profile)
					}
				case <-timeout:
					t.Fatal("replacement worker did not start")
				}
			}
		})
	}
}

func TestKeepAliveRulePersistenceErrors(t *testing.T) {
	blockedDir := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(blockedDir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	m := NewKeepAliveManager(&fakeGateway{}, newFakeStore(), NewEventBroker(10), DefaultKeepAliveConfig(), NewStateStore(blockedDir))
	if _, err := m.UpsertRule(KeepAliveRule{ID: "new"}); err == nil {
		t.Error("UpsertRule succeeded after a failed state save")
	}
	if _, err := m.DeleteRule("default"); err == nil {
		t.Error("DeleteRule succeeded after a failed state save")
	}

	srv, err := NewServer(Options{Gateway: &fakeGateway{}, Store: newFakeStore(), StateStore: NewStateStore(blockedDir)})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/v1/keepalive/rules", `{"id":"new"}`},
		{http.MethodDelete, "/api/v1/keepalive/rules/default", ""},
	} {
		t.Run(tc.method, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			rec := httptest.NewRecorder()
			srv.Handler().ServeHTTP(rec, req)
			if rec.Code != http.StatusInternalServerError {
				t.Fatalf("got HTTP %d, want HTTP 500", rec.Code)
			}
			var body apiEnvelope
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.OK || body.Error == nil || body.Error.Message == "" {
				t.Fatalf("expected error JSON, got %s", rec.Body.String())
			}
		})
	}
}

type countingProfileKeyring struct {
	*memoryKeyring
	writes int
}

func (m *countingProfileKeyring) Set(service, user, value string) error {
	m.writes++
	return m.memoryKeyring.Set(service, user, value)
}

func TestHandleProfilesUpsertInvalidBindIPNeverWritesKeyring(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "private")
	store := &config.Store{Path: filepath.Join(dir, "config.yaml")}
	if err := store.Save(config.Default()); err != nil {
		t.Fatal(err)
	}
	kr := &countingProfileKeyring{memoryKeyring: newMemoryKeyring()}
	srv, err := NewServer(Options{
		ConfigBaseDir: dir,
		Gateway:       &fakeGateway{},
		Store:         store,
		Keyring:       kr,
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "https://example.test/api/v1/profiles", strings.NewReader(`{
		"name":"campus", "username":"test-user", "provider":"keyring", "secret":"synthetic-placeholder", "bind_ip":"invalid"
	}`))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got HTTP %d, want HTTP 400", rec.Code)
	}
	if kr.writes != 0 {
		t.Fatalf("invalid profile attempted %d keyring writes", kr.writes)
	}
}
