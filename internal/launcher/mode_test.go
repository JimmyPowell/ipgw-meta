package launcher

import (
	"bytes"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

func TestModeShowSetAndDispatch(t *testing.T) {
	configDir := t.TempDir()
	binPath := filepath.Join(t.TempDir(), "ipgw")

	// 1. Default show returns install_default.
	var stdout, stderr bytes.Buffer
	exit := Execute(Options{
		Args:           []string{"mode", "--json"},
		InstallDefault: "meta",
		Stdout:         &stdout,
		Stderr:         &stderr,
		lookupEnv:      func(string) (string, bool) { return "", false },
		userConfigDir:  func() (string, error) { return configDir, nil },
		executable:     func() (string, error) { return binPath, nil },
		runChild: func(string, []string, io.Reader, io.Writer, io.Writer) (int, error) {
			t.Fatal("mode show must not execute child binary")
			return 0, nil
		},
	})
	if exit != 0 {
		t.Fatalf("mode show exit=%d stderr=%q", exit, stderr.String())
	}
	var env struct {
		OK      bool           `json:"ok"`
		Command string         `json:"command"`
		Data    map[string]any `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil || !env.OK || env.Data["mode"] != "meta" || env.Data["source"] != "install_default" {
		t.Fatalf("unexpected mode show JSON: %s (err=%v)", stdout.String(), err)
	}

	// 2. Set mode to legacy and verify persistence + dispatch.
	stdout.Reset()
	stderr.Reset()
	exit = Execute(Options{
		Args:           []string{"mode", "set", "legacy"},
		InstallDefault: "meta",
		Stdout:         &stdout,
		Stderr:         &stderr,
		lookupEnv:      func(string) (string, bool) { return "", false },
		userConfigDir:  func() (string, error) { return configDir, nil },
		executable:     func() (string, error) { return binPath, nil },
	})
	if exit != 0 || !strings.Contains(stdout.String(), "legacy") {
		t.Fatalf("mode set legacy exit=%d stdout=%q stderr=%q", exit, stdout.String(), stderr.String())
	}

	var invokedTarget string
	exit = Execute(Options{
		Args:           []string{"status"},
		InstallDefault: "meta",
		Stdout:         &stdout,
		Stderr:         &stderr,
		lookupEnv:      func(string) (string, bool) { return "", false },
		userConfigDir:  func() (string, error) { return configDir, nil },
		executable:     func() (string, error) { return binPath, nil },
		runChild: func(path string, _ []string, _ io.Reader, _, _ io.Writer) (int, error) {
			invokedTarget = filepath.Base(path)
			return 0, nil
		},
	})
	if exit != 0 || invokedTarget != "ipgw-legacy" {
		t.Fatalf("dispatch after mode set legacy: exit=%d target=%q", exit, invokedTarget)
	}

	// 3. Setting mode while IPGW_MODE is active warns on stderr.
	stdout.Reset()
	stderr.Reset()
	exit = Execute(Options{
		Args:           []string{"mode", "set", "meta"},
		InstallDefault: "meta",
		Stdout:         &stdout,
		Stderr:         &stderr,
		lookupEnv: func(k string) (string, bool) {
			if k == ModeEnvironment {
				return "legacy", true
			}
			return "", false
		},
		userConfigDir: func() (string, error) { return configDir, nil },
		executable:    func() (string, error) { return binPath, nil },
	})
	if exit != 0 || !strings.Contains(stderr.String(), "IPGW_MODE=legacy") {
		t.Fatalf("expected env override warning: exit=%d stderr=%q", exit, stderr.String())
	}

	// 4. Invalid target mode rejected with exit 2.
	stdout.Reset()
	stderr.Reset()
	exit = Execute(Options{
		Args:           []string{"mode", "set", "bogus"},
		InstallDefault: "meta",
		Stdout:         &stdout,
		Stderr:         &stderr,
		lookupEnv:      func(string) (string, bool) { return "", false },
		userConfigDir:  func() (string, error) { return configDir, nil },
	})
	if exit != 2 {
		t.Fatalf("invalid mode set exit=%d, want 2", exit)
	}
}

func TestLauncherModeHelp(t *testing.T) {
	const jsonHelp = `{"schema_version":1,"command":"mode.help","ok":true,"data":{"command":"mode"}}`
	var humanHelp string
	for _, args := range [][]string{
		{"mode", "--help"}, {"mode", "-h"}, {"help", "mode"},
		{"--mode", "legacy", "help", "mode"}, {"--mode=meta", "help", "mode"},
		{"--mode", "meta", "mode", "--help"}, {"--mode=legacy", "mode", "-h"},
	} {
		for _, flag := range []string{"", "--json", "--output=json"} {
			request := append([]string{}, args...)
			if flag != "" {
				request = append(request, flag)
			}
			var stdout, stderr bytes.Buffer
			code := Execute(Options{
				Args: request, Stdout: &stdout, Stderr: &stderr,
				lookupEnv:     func(string) (string, bool) { t.Fatal("help looked up mode"); return "", false },
				userConfigDir: func() (string, error) { t.Fatal("help read configuration"); return "", nil },
				executable:    func() (string, error) { t.Fatal("help attempted dispatch"); return "", nil },
			})
			got := strings.TrimSpace(stdout.String())
			if code != 0 || stderr.Len() != 0 {
				t.Fatalf("%v: exit %d, stderr %q", request, code, stderr.String())
			}
			if flag != "" {
				if got != jsonHelp {
					t.Fatalf("%v: unexpected JSON %q", request, got)
				}
				continue
			}
			if humanHelp == "" {
				humanHelp = got
			}
			if got != humanHelp || !strings.Contains(got, "ipgw mode set <meta|legacy>") || !strings.Contains(got, "IPGW_MODE") {
				t.Fatalf("%v: unexpected help %q", request, got)
			}
		}
	}
}

func TestShortVersionFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	exit := Execute(Options{
		Args:    []string{"-V"},
		Version: "1.4.0-test",
		Stdout:  &stdout,
		Stderr:  &stderr,
	})
	if exit != 0 || strings.TrimSpace(stdout.String()) != "IPGW-Meta 1.4.0-test" {
		t.Fatalf("launcher -V exit=%d stdout=%q stderr=%q", exit, stdout.String(), stderr.String())
	}
}
