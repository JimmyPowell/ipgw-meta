package keepalive

import (
	"context"
	"errors"
	"net/netip"
	"path/filepath"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

var ErrLockUnavailable = errors.New("keepalive lock unavailable")

// Retryable reports whether a failed round may be scheduled again.
func Retryable(err error) bool {
	if errors.Is(err, context.Canceled) {
		return false
	}
	var sdk *ipgw.Error
	return errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &sdk) && sdk != nil && sdk.Code == ipgw.CodeNetwork && sdk.Retryable)
}

type Gateway interface {
	Login(context.Context, app.LoginOptions) (ipgw.LoginResult, error)
}

type Event struct {
	State      string
	RetryAfter time.Duration
}
type Target struct {
	Name     string
	bind     string
	override string
	username string
	ref      config.CredentialRef
}

func Resolve(store *config.Store, name, override string) (Target, error) {
	cfg, _, err := store.Load()
	if err != nil {
		return Target{}, err
	}
	p, name, err := cfg.Profile(name)
	if err != nil {
		return Target{}, err
	}
	if p.Credential.Provider != config.ProviderEnv && p.Credential.Provider != config.ProviderFile {
		return Target{}, errors.New("keepalive requires env or file")
	}
	bind := override
	if bind == "" {
		bind = p.Network.BindIP
	}
	if bind != "" {
		ip, err := netip.ParseAddr(bind)
		if err != nil || !ip.Is4() || ip.IsUnspecified() || ip.IsMulticast() {
			return Target{}, errors.New("invalid binding")
		}
		bind = ip.String()
	}
	return Target{Name: name, bind: bind, override: override, username: p.Username, ref: p.Credential}, nil
}

func (t Target) Run(ctx context.Context, store *config.Store, gw Gateway, method ipgw.AuthMethod, interval time.Duration, notify func(Event)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if (method != ipgw.AuthMethodKey && method != ipgw.AuthMethodPassword) || interval < 15*time.Second || interval > time.Hour {
		return &ipgw.Error{Code: ipgw.CodeInvalidArgument, Message: "invalid keepalive method or interval"}
	}
	var group Group
	release, err := group.Acquire(t.bind)
	if err != nil {
		reason := ErrLockUnavailable
		if errors.Is(err, ErrBusy) {
			reason = ErrBusy
		}
		return &ipgw.Error{Code: ipgw.CodeConfig, Message: reason.Error(), Cause: reason}
	}
	defer release()
	return t.loop(ctx, store, gw, method, interval, notify, sleep)
}

func sleep(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (t Target) loop(ctx context.Context, store *config.Store, gw Gateway, method ipgw.AuthMethod, interval time.Duration, notify func(Event), wait func(context.Context, time.Duration) error) error {
	bind := app.BindDefaultRoute
	if t.bind != "" {
		bind = app.BindExplicitIP
	}
	// Supply both pinned dependencies so app.Login cannot reread a replacement
	// profile between the generation check and its authentication preflight.
	opts := app.LoginOptions{
		RequestOptions:   app.RequestOptions{Profile: t.Name, BindPolicy: bind, BindIP: t.bind},
		ExpectedUsername: t.username, Method: method, SwitchPolicy: app.SwitchForceRefuse,
		Credentials: app.ManagedCredentials(t.ref, config.ProviderOptions{BaseDir: filepath.Dir(store.Path)}),
	}
	var last Event
	emit := func(event Event) {
		if notify != nil && event != last {
			notify(event)
		}
		last = event
	}
	emit(Event{State: "starting"})
	defer emit(Event{State: "stopped"})
	backoff := interval
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		current, err := Resolve(store, t.Name, t.override)
		if err != nil || current != t {
			return &ipgw.Error{Code: ipgw.CodeConfig, Message: "keepalive target changed or unavailable"}
		}
		round, cancel := context.WithTimeout(ctx, 25*time.Second)
		result, err := gw.Login(round, opts)
		cancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		delay := interval
		if err != nil {
			if !Retryable(err) {
				return err
			}
			delay = backoff
			backoff = min(2*backoff, max(interval, 5*time.Minute))
			emit(Event{State: "backoff", RetryAfter: delay})
		} else {
			if result.Status.Session != ipgw.SessionOnline || (result.Outcome != ipgw.LoginAlreadyOnline && result.Outcome != ipgw.LoginLoggedIn) {
				return &ipgw.Error{Code: ipgw.CodeAuthentication, Message: "keepalive did not confirm an online session"}
			}
			if result.Status.Username != t.username {
				return &ipgw.Error{Code: ipgw.CodeSessionConflict, Message: "keepalive found a different online account"}
			}
			if result.Outcome == ipgw.LoginLoggedIn {
				emit(Event{State: "reconnected"})
			}
			emit(Event{State: "online"})
			backoff = interval
		}
		if err = wait(ctx, delay); err != nil {
			return err
		}
	}
}
