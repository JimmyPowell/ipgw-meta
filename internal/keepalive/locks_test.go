package keepalive

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestGroupTransitions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "locks")
	ui, cli, other := &Group{dir: dir}, &Group{dir: dir}, &Group{dir: dir}
	take := func(g *Group, bind string) func() {
		t.Helper()
		release, err := g.Acquire(bind)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(release)
		return release
	}
	busy := func(g *Group, bind string) {
		t.Helper()
		if release, err := g.Acquire(bind); !errors.Is(err, ErrBusy) {
			if release != nil {
				release()
			}
			t.Fatalf("expected busy, got %v", err)
		}
	}
	const a, b = "192.0.2.10", "192.0.2.11"
	first := take(ui, a)
	second := take(ui, a)
	first()
	busy(cli, a)
	busy(cli, "")
	dropB := take(cli, b)
	busy(ui, "")
	busy(other, a)
	busy(other, "")
	dropB()
	dropDefault := take(ui, "")
	busy(cli, b)
	busy(cli, "")
	dropDefault()
	dropB = take(cli, b)
	busy(other, a)
	second()
	take(other, a)()
	dropB()
	take(other, "")()
}

func TestProcessLock(t *testing.T) {
	if dir := os.Getenv("IPGW_TEST_CHILD_LOCK_DIR"); dir != "" {
		g := Group{dir: dir}
		if _, err := g.Acquire(""); err != nil {
			t.Fatal(err)
		}
		fmt.Println("held")
		_, _ = os.Stdin.Read(make([]byte, 1))
		os.Exit(0) // simulate process exit without release
	}
	dir := filepath.Join(t.TempDir(), "locks")
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestProcessLock$")
	cmd.Env = append(os.Environ(), "IPGW_TEST_CHILD_LOCK_DIR="+dir)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()
	var msg string
	if _, err = fmt.Fscanln(out, &msg); err != nil || msg != "held" {
		t.Fatal(msg, err)
	}
	g := Group{dir: dir}
	if r, err := g.Acquire("192.0.2.10"); !errors.Is(err, ErrBusy) {
		if r != nil {
			r()
		}
		t.Fatalf("child lock not enforced: %v", err)
	}
	stdin.Close()
	if err = cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	release, err := g.Acquire("")
	if err != nil {
		t.Fatal(err)
	}
	release()
}

func TestDelayedDowngrade(t *testing.T) {
	for _, action := range []string{"recover", "reacquire", "release"} {
		t.Run(action, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "locks")
			ui, other := &Group{dir: dir}, &Group{dir: dir}
			take := func(bind string) func() {
				t.Helper()
				release, err := ui.Acquire(bind)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(release)
				return release
			}
			const a, b = "192.0.2.10", "192.0.2.11"
			drop := take(a)
			dropDefault := take("")
			blocker, err := ui.lock("admission", true)
			if err != nil {
				t.Fatal(err)
			}
			dropDefault()
			ui.mu.Lock()
			pending := ui.retry != nil
			ui.mu.Unlock()
			blocker.Close()
			if !pending {
				t.Fatal("downgrade failure was ignored")
			}
			switch action {
			case "release":
				drop()
				take("")
			case "reacquire":
				take("")
			case "recover":
				deadline := time.Now().Add(4 * time.Second)
				for {
					release, err := other.Acquire(b)
					if err == nil {
						release()
						break
					}
					if !errors.Is(err, ErrBusy) || time.Now().After(deadline) {
						t.Fatal("unrelated exit did not recover", err)
					}
					time.Sleep(20 * time.Millisecond)
				}
			}
			ui.mu.Lock()
			pending = ui.retry != nil
			ui.mu.Unlock()
			if pending {
				t.Fatal("stale downgrade timer")
			}
			busy := b
			if action == "recover" {
				busy = a
			}
			if release, err := other.Acquire(busy); !errors.Is(err, ErrBusy) {
				if release != nil {
					release()
				}
				t.Fatal("lost reservation", err)
			}
		})
	}
}
