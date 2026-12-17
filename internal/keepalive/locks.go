// Package keepalive contains the foreground scheduler and the process locks
// shared by the command-line client and the UI's independent rule manager.
package keepalive

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

var ErrBusy = errors.New("keepalive exit in use")

// Group owns a set of reservations for one scheduler. The empty binding
// overlaps every address in OTHER groups. A UI may have multiple local rules.
type Group struct {
	mu    sync.Mutex
	dir   string
	gate  *os.File
	held  map[string]*reservation
	retry *time.Timer // one delayed downgrade per group
	guard *os.File    // admission retained only if both gate modes failed
}
type reservation struct {
	refs int
	file *os.File
}

func (g *Group) init() error {
	if g.held != nil {
		return nil
	}
	if g.dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return err
		}
		g.dir = filepath.Join(base, "ipgw-meta-locks")
	}
	if err := os.MkdirAll(g.dir, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(g.dir)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("invalid lock directory")
	}
	if err := config.RestrictPrivateDirectory(g.dir); err != nil {
		return err
	}
	g.held = make(map[string]*reservation)
	return nil
}

// Serialize mode changes because converting a shared lock to an exclusive
// one is not atomic on every supported OS. Admission normally lasts only
// for local lock operations, never for a network request.
func (g *Group) admission() (*os.File, error) {
	// Never wait indefinitely for a suspended process while holding the UI mutex.
	deadline := time.Now().Add(250 * time.Millisecond)
	for {
		f, err := g.lock("admission", true)
		if !errors.Is(err, ErrBusy) || time.Now().After(deadline) {
			return f, err
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (g *Group) lock(name string, exclusive bool) (*os.File, error) {
	f, err := config.OpenPrivateLockFile(filepath.Join(g.dir, name+".lock"))
	if err != nil {
		return nil, err
	}
	if err = lockFile(f, exclusive); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func (g *Group) Acquire(bind string) (func(), error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if bind != "" {
		addr, err := netip.ParseAddr(bind)
		if err != nil || !addr.Is4() || addr.IsUnspecified() || addr.IsMulticast() {
			return nil, errors.New("invalid keepalive binding")
		}
		bind = addr.String()
	}
	if err := g.init(); err != nil {
		return nil, err
	}
	release := sync.OnceFunc(func() { g.release(bind) })
	if r := g.held[bind]; r != nil {
		r.refs++
		return release, nil
	}
	if g.guard != nil {
		return nil, ErrLockUnavailable
	}
	admission, err := g.admission()
	if err != nil {
		return nil, err
	}
	defer g.releaseAdmission(admission)
	if g.gate == nil {
		g.gate, err = g.lock("routes", bind == "")
		if err != nil {
			return nil, err
		}
	} else if bind == "" {
		if g.retry != nil {
			// A pending downgrade still holds the exclusive gate.
			g.cancelDowngrade()
		} else if err = g.changeMode(admission, true); err != nil {
			return nil, err
		}
	}
	r := &reservation{refs: 1}
	if bind != "" {
		r.file, err = g.lock(fmt.Sprintf("exit-%x", sha256.Sum256([]byte(bind))), true)
		if err != nil {
			if len(g.held) == 0 {
				g.gate.Close()
				g.gate = nil
			}
			return nil, err
		}
	}
	g.held[bind] = r
	return release, nil
}

func (g *Group) release(bind string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	r := g.held[bind]
	r.refs--
	if r.refs > 0 {
		return
	}
	delete(g.held, bind)
	if r.file != nil {
		r.file.Close()
	}
	if len(g.held) == 0 {
		g.cancelDowngrade()
		g.gate.Close()
		g.gate = nil
		if g.guard != nil {
			g.guard.Close()
			g.guard = nil
		}
	} else if bind == "" {
		g.downgrade()
	}
}

// All transitions and timer callbacks are serialized by g.mu. A busy or
// temporarily unavailable admission file must not pin an exclusive gate for
// the remaining lifetime of the explicit routes.
func (g *Group) downgrade() {
	if g.guard != nil {
		if lockFile(g.gate, false) == nil {
			g.guard.Close()
			g.guard = nil
			return
		}
	} else if guard, err := g.lock("admission", true); err == nil {
		defer g.releaseAdmission(guard)
		if g.changeMode(guard, false) == nil {
			return
		}
	}
	g.scheduleDowngrade()
}

func (g *Group) scheduleDowngrade() {
	var retry *time.Timer
	retry = time.AfterFunc(250*time.Millisecond, func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		if g.retry != retry {
			return
		}
		g.retry = nil
		g.downgrade()
	})
	g.retry = retry
}

func (g *Group) cancelDowngrade() {
	if g.retry != nil {
		g.retry.Stop()
		g.retry = nil
	}
}

func (g *Group) releaseAdmission(guard *os.File) {
	if g.guard != guard {
		guard.Close()
	}
}

func (g *Group) changeMode(guard *os.File, exclusive bool) error {
	if err := unlockFile(g.gate); err != nil {
		return err
	}
	if err := lockFile(g.gate, exclusive); err != nil {
		// Restore the previous mode while still owning admission. If even
		// restoration fails, guard all explicit reservations with admission
		// until the shared lock can be reacquired.
		if restoreErr := lockFile(g.gate, !exclusive); restoreErr != nil {
			g.guard = guard
			if exclusive {
				g.scheduleDowngrade()
			}
			return errors.Join(ErrLockUnavailable, restoreErr)
		}
		return err
	}
	return nil
}
