package webui

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/UnbalancedCat/ipgw-meta/internal/config"
	"golang.org/x/sys/windows"
)

func TestExistingInheritedDirectoryIsNotRepaired(t *testing.T) {
	dir := filepath.Join(privateTestDir(t), "inherited")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if dataDirectoryState(dir) != "invalid" {
		t.Fatal("expected inherited DACL")
	}
	if config.EnsurePrivateDirectory(dir) == nil || SaveWebConfig(DefaultWebConfigPath(dir), DefaultWebConfig()) == nil || checkConfigDirWritable(dir) {
		t.Fatal("accepted inherited root")
	}
	if _, err := NewServer(Options{ConfigBaseDir: dir, Store: &config.Store{Path: filepath.Join(dir, "config.yaml")}, Gateway: &fakeGateway{}}); err != nil {
		t.Fatal(err)
	}
	if dataDirectoryState(dir) != "invalid" {
		t.Fatal("unexpected permission change")
	}
	if entries, e := os.ReadDir(dir); e != nil || len(entries) > 0 {
		t.Fatal("wrote to inherited root", e)
	}
}

func checkLockProtection(t *testing.T, dir string, want bool) {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(filepath.Join(dir, "config.yaml.lock"), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	control, _, err := sd.Control()
	if err != nil || (control&windows.SE_DACL_PROTECTED != 0) != want {
		t.Fatalf("expected protected lock=%t, control=%#x err=%v", want, control, err)
	}
}

func prepareLegacyLock(t *testing.T, dir string) {
	t.Helper()
	if err := config.EnsurePrivateDirectory(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml.lock"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	checkLockProtection(t, dir, false)
}

func TestColdConfigLegacyLock(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cfg")
	prepareLegacyLock(t, dir)
	runConfigInitializers(t, dir, "concurrent")
	checkLockProtection(t, dir, true)
	checkInitializedConfig(t, dir, "concurrent")
	checkLockProtection(t, dir, true)
}

// Run the same offline entry paths in separate OS processes. The parent
// releases all three only after each child has started, before any config I/O.
func TestWindowsConfigInitProcesses(t *testing.T) {
	for _, scenario := range []string{"fresh", "legacy"} {
		t.Run(scenario, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "cfg")
			if scenario == "legacy" {
				prepareLegacyLock(t, dir)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			type child struct {
				action string
				cmd    *exec.Cmd
				start  io.WriteCloser
				output *bufio.Reader
			}
			var children []child
			for _, action := range []string{"desktop", "web", "cli"} {
				cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestWindowsConfigInitChild$")
				cmd.Env = append(os.Environ(), "IPGW_TEST_INIT_ACTION="+action)
				cmd.Dir = filepath.Dir(dir)
				cmd.Stderr = os.Stderr
				in, err := cmd.StdinPipe()
				if err != nil {
					t.Fatal(err)
				}
				out, err := cmd.StdoutPipe()
				if err != nil {
					t.Fatal(err)
				}
				if err := cmd.Start(); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if cmd.ProcessState == nil {
						_ = cmd.Wait()
					}
				})
				reader := bufio.NewReader(out)
				if line, err := reader.ReadString('\n'); err != nil || line != "ready\n" {
					t.Fatalf("%s child not ready: %q %v", action, line, err)
				}
				children = append(children, child{action, cmd, in, reader})
			}
			for _, c := range children {
				if _, err := c.start.Write([]byte{1}); err != nil {
					t.Fatal(err)
				}
				_ = c.start.Close()
			}
			for _, c := range children {
				output, readErr := io.ReadAll(c.output)
				if err := c.cmd.Wait(); err != nil || readErr != nil {
					t.Fatalf("%s child: wait=%v read=%v %s", c.action, err, readErr, output)
				}
			}
			checkLockProtection(t, dir, true)
			checkInitializedConfig(t, dir, "concurrent")
			checkLockProtection(t, dir, true)
		})
	}
}

func TestWindowsConfigInitChild(t *testing.T) {
	action := os.Getenv("IPGW_TEST_INIT_ACTION")
	if action == "" {
		return
	}
	base, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fmt.Println("ready")
	var signal [1]byte
	if _, err := io.ReadFull(os.Stdin, signal[:]); err != nil || signal[0] != 1 {
		t.Fatal("missing parent start signal")
	}
	if err := initializeConfig(filepath.Join(base, "cfg"), action); err != nil {
		t.Fatal(err)
	}
}
