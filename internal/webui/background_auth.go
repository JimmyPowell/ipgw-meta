package webui

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
	"github.com/UnbalancedCat/ipgw-meta/internal/keepalive"
)

// Purpose is a user's declaration, not proof that the current value works.
// Do not put references, passwords, or copies of profiles into this file.
type sourceDeclaration struct {
	Source     string `json:"source"`
	Purpose    string `json:"purpose"`
	Generation string `json:"generation"`
	Rejected   uint64 `json:"rejected,omitempty"`
}

type authLedger struct {
	Epoch   string                       `json:"epoch,omitempty"`
	Version int                          `json:"version"`
	Sources map[string]sourceDeclaration `json:"sources"`
	Rules   map[string]ruleConsent       `json:"rules"`
}

type authSnapshot struct {
	Purpose, Binding string
	Rejected         uint64
}

type backgroundAuth struct {
	path, base     string
	desktopKeyring bool
	legacy         bool
	keyring        config.KeyringBackend
	// An unresponsive native read cannot be forcibly interrupted. Never start
	// another one until the previous one actually returns.
	readSlot    chan struct{}
	readTimeout time.Duration
	changed     chan struct{}
	wake        chan struct{}
	mu          sync.Mutex
	memory      []byte // no configured storage (embedded tests)
}

func newBackgroundAuth(s *Server) *backgroundAuth {
	dir, file, _, _ := s.resolvedConfigPaths()
	b := &backgroundAuth{base: filepath.Dir(file), desktopKeyring: runtime.GOOS == "windows" && s.opts.Window != nil,
		keyring: s.opts.Keyring, readSlot: make(chan struct{}, 1), readTimeout: 5 * time.Second,
		changed: make(chan struct{}, 1), wake: make(chan struct{}, 1)}
	if dir != "" {
		b.path = filepath.Join(dir, "ui-auth", digest(filepath.Clean(file))[:16]+".json")
	}
	// A separate marker prevents a lost ledger from granting legacy consent.
	// Restore never calls this migration.
	err := b.transact(true, func(*authLedger) error { return nil })
	if err != nil {
		b.legacy = false
	}
	return b
}

var errAuthState = errors.New("本机凭据用途记录不可用，请检查文件或权限")
var errAuthorizationChanged = errors.New("配置或授权已变化，请重新确认")
var errCredentialsRejected = errors.New("统一认证拒绝了此来源，请检查凭据后重试")

func (b *backgroundAuth) transact(init bool, fn func(*authLedger) error) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	run := func(data []byte) ([]byte, error) {
		var state authLedger
		fresh := len(data) == 0
		if fresh {
			if !init {
				return nil, errAuthState
			}
			if b.path != "" {
				if _, e := os.Lstat(b.path); !os.IsNotExist(e) {
					return nil, errAuthState
				}
				if _, e := os.Lstat(b.path + ".installed"); !os.IsNotExist(e) {
					return nil, errAuthState
				}
				if e := config.WritePrivateFile(b.path+".installed", []byte("1\n")); e != nil {
					return nil, errAuthState
				}
			}
			b.legacy = true
			state = emptyLedger()
		} else {
			var valid bool
			if state, valid = parseLedger(data); !valid {
				return nil, errAuthState
			}
		}
		if err := fn(&state); err != nil {
			return nil, err
		}
		next, err := json.Marshal(state)
		if err != nil {
			return nil, errAuthState
		}
		if bytes.Equal(next, data) {
			return nil, nil
		}
		return next, nil
	}
	var err error
	if b.path == "" {
		var next []byte
		next, err = run(b.memory)
		if err == nil && next != nil {
			b.memory = next
		}
	} else {
		if err = config.EnsurePrivateDirectory(filepath.Dir(filepath.Dir(b.path))); err == nil {
			err = config.UpdatePrivateCache(b.path, run)
		}
	}
	if err != nil && !errors.Is(err, errAuthorizationChanged) && !errors.Is(err, errCredentialsRejected) {
		return errAuthState
	}
	return err
}

func validPurpose(p string) bool { return p == "password" || p == "key" || p == "unknown" }
func sourceID(name string, src config.Profile) string {
	return digest("source", name, src.Username, string(src.Credential.Provider), src.Credential.Reference)
}
func (d *authLedger) snapshot(name string, src config.Profile) authSnapshot {
	k := sourceID(name, src)
	a := d.Sources[digest(name)]
	if a.Source != k {
		a = sourceDeclaration{Purpose: "unknown"}
	}
	binding := digest(k, a.Purpose, a.Generation)
	if d.Epoch != "" {
		binding = digest(binding, d.Epoch)
	}
	return authSnapshot{Purpose: a.Purpose, Binding: binding, Rejected: a.Rejected}
}
func (b *backgroundAuth) snapshot(name string, src config.Profile) (snap authSnapshot, err error) {
	if b == nil {
		return (&authLedger{}).snapshot(name, src), nil
	}
	err = b.transact(false, func(d *authLedger) error { snap = d.snapshot(name, src); return nil })
	return
}
func (b *backgroundAuth) editRules(fn func(map[string]ruleConsent) error) error {
	return b.transact(false, func(d *authLedger) error { return fn(d.Rules) })
}

func (b *backgroundAuth) declare(name string, src config.Profile, purpose string, force bool) error {
	return b.declareBound(name, src, purpose, force, "")
}
func (b *backgroundAuth) declareBound(name string, src config.Profile, purpose string, force bool, expected string) error {
	if !validPurpose(purpose) || src.Credential.Provider == config.ProviderPrompt && purpose != "unknown" {
		return errParams
	}
	return b.transact(false, func(d *authLedger) error {
		current := d.snapshot(name, src)
		if expected != "" && current.Binding != expected {
			return errAuthorizationChanged
		}
		if !force && current.Purpose == purpose {
			return nil
		}
		d.Sources[digest(name)] = sourceDeclaration{Source: sourceID(name, src), Purpose: purpose, Generation: rand.Text()}
		return nil
	})
}
func (b *backgroundAuth) forget(name string) error {
	return b.transact(false, func(d *authLedger) error { delete(d.Sources, digest(name)); return nil })
}

func (b *backgroundAuth) recordFailure(name string, src config.Profile, err error, expected ...string) {
	if b == nil || ipgw.BusinessHelpIDOf(err) != ipgw.HelpIDCASCredentials {
		return
	}
	_ = b.transact(false, func(d *authLedger) error {
		if len(expected) > 0 && expected[0] != d.snapshot(name, src).Binding {
			return nil
		}
		id := sourceID(name, src)
		k := digest(name)
		a := d.Sources[k]
		if a.Source != "" && a.Source != id {
			return nil
		}
		if a.Source == "" {
			a = sourceDeclaration{Source: id, Purpose: "unknown"}
		}
		// Keep the binding stable when the first rejection is for a legacy
		// source; only the counter changes, not the scope of its authorization.
		a.Rejected++
		d.Sources[k] = a
		return nil
	})
	select {
	case b.changed <- struct{}{}:
	default:
	}
}

func (b *backgroundAuth) acquire(ctx context.Context, name string, src config.Profile, priority bool) (func(), error) {
	if b == nil {
		return func() {}, ctx.Err()
	}
	if b.path == "" {
		return func() {}, ctx.Err()
	}
	return keepalive.AcquireAuthentication(ctx, b.path+"."+sourceID(name, src), priority)
}

// Called by the desktop event loop. UI focus and ordinary network events
// deliberately never send a signal here.
func (s *Server) SystemDidWake() {
	if !s.bg.desktopKeyring {
		return
	}
	select {
	case s.bg.wake <- struct{}{}:
	default:
	}
}

// A UI sharing this configuration can change a declaration or reject a
// source while all our workers are paused. Poll only file metadata for UI
// updates. Actual reads and logins always revalidate under the source lock.
type authFileStamp struct {
	mtime time.Time
	size  int64
}

func authStamp(path string) authFileStamp {
	if path != "" {
		if fi, err := os.Lstat(path); err == nil {
			return authFileStamp{fi.ModTime(), fi.Size()}
		}
	}
	return authFileStamp{}
}

func (s *Server) watchAuth(ctx context.Context) {
	changes := time.NewTicker(2 * time.Second)
	defer changes.Stop()
	s.watchAuthChanges(ctx, changes.C)
}

func (s *Server) watchAuthChanges(ctx context.Context, changes <-chan time.Time) {
	_, file, _, _ := s.resolvedConfigPaths()
	stamps := func() [2]authFileStamp {
		return [2]authFileStamp{authStamp(s.bg.path), authStamp(file)}
	}
	seen := stamps()
	var timer *time.Timer
	var wake <-chan time.Time
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case <-changes:
			next := stamps()
			if next == seen {
				continue
			}
			seen = next
			s.keepAlive.refreshAuth()
			s.refreshHistoryAuth()
			s.broker.Publish("history_changed", map[string]bool{"profiles": true})
		case <-s.bg.changed:
			s.keepAlive.refreshAuth()
			s.refreshHistoryAuth()
		case <-s.bg.wake:
			if timer == nil {
				timer = time.NewTimer(5 * time.Second)
			} else {
				timer.Reset(5 * time.Second)
			}
			wake = timer.C
		case <-wake:
			wake = nil
			s.keepAlive.wakeCredentials()
			s.wakeHistory()
		}
	}
}
