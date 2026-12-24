package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/UnbalancedCat/ipgw-meta/internal/config"
	"github.com/UnbalancedCat/ipgw-meta/internal/updater"
)

type stubUpdater struct {
	checkRes updater.CheckResult
	checkErr error
	applyRes updater.ApplyResult
	applyErr error
	checks   int
	applies  int
}

func (s *stubUpdater) Check(context.Context) (updater.CheckResult, error) {
	s.checks++
	return s.checkRes, s.checkErr
}

func (s *stubUpdater) Apply(context.Context, updater.CheckResult) (updater.ApplyResult, error) {
	s.applies++
	return s.applyRes, s.applyErr
}

func TestUpdateCommandModesAndGuards(t *testing.T) {
	avail := updater.CheckResult{
		CurrentVersion:  "v1.4.0",
		LatestVersion:   "v1.5.0",
		UpdateAvailable: true,
		Platform:        "windows-amd64",
		AssetName:       "ipgw-meta-windows-amd64.zip",
	}
	applied := updater.ApplyResult{
		Outcome:        "updated",
		CurrentVersion: "v1.4.0",
		TargetVersion:  "v1.5.0",
		Platform:       "windows-amd64",
		Layout:         "standalone",
		UpdatedEntries: 3,
	}

	t.Run("meta update --check --json", func(t *testing.T) {
		up := &stubUpdater{checkRes: avail}
		gw := &recordingGateway{}
		var stdout, stderr bytes.Buffer
		exit := Execute(context.Background(), Options{
			Mode:       ModeMeta,
			Args:       []string{"update", "--check", "--json"},
			NewGateway: func(config.Paths) Gateway { return gw },
			Updater:    up,
			Out:        &stdout,
			Err:        &stderr,
		})
		if exit != 0 || up.checks != 1 || up.applies != 0 || gw.totalCalls() != 0 {
			t.Fatalf("exit=%d checks=%d applies=%d gw=%d stderr=%q", exit, up.checks, up.applies, gw.totalCalls(), stderr.String())
		}
		env := decodeSingleEnvelope(t, stdout.Bytes())
		if env["command"] != "update" || env["ok"] != true {
			t.Fatalf("unexpected envelope: %#v", env)
		}
	})

	t.Run("non-TTY update without --yes fails with exit 2", func(t *testing.T) {
		up := &stubUpdater{checkRes: avail}
		var stdout, stderr bytes.Buffer
		exit := Execute(context.Background(), Options{
			Mode:       ModeMeta,
			Args:       []string{"update"},
			NewGateway: func(config.Paths) Gateway { return &recordingGateway{} },
			Updater:    up,
			IsTTY:      false,
			Out:        &stdout,
			Err:        &stderr,
		})
		if exit != 2 || up.checks != 0 || up.applies != 0 {
			t.Fatalf("exit=%d checks=%d applies=%d", exit, up.checks, up.applies)
		}
	})

	for _, mode := range []Mode{ModeMeta, ModeLegacy} {
		t.Run(string(mode)+" update -y applies update", func(t *testing.T) {
			up := &stubUpdater{checkRes: avail, applyRes: applied}
			var stdout, stderr bytes.Buffer
			exit := Execute(context.Background(), Options{
				Mode:       mode,
				Args:       []string{"update", "-y"},
				NewGateway: func(config.Paths) Gateway { return &recordingGateway{} },
				Updater:    up,
				Out:        &stdout,
				Err:        &stderr,
			})
			if exit != 0 || up.checks != 1 || up.applies != 1 || !strings.Contains(stdout.String(), "v1.5.0") {
				t.Fatalf("exit=%d checks=%d applies=%d stdout=%q stderr=%q", exit, up.checks, up.applies, stdout.String(), stderr.String())
			}
		})
	}

	t.Run("legacy update --check reuses updater", func(t *testing.T) {
		up := &stubUpdater{checkRes: avail}
		var stdout, stderr bytes.Buffer
		exit := Execute(context.Background(), Options{
			Mode:       ModeLegacy,
			Args:       []string{"update", "--check"},
			NewGateway: func(config.Paths) Gateway { return &recordingGateway{} },
			Updater:    up,
			Out:        &stdout,
			Err:        &stderr,
		})
		if exit != 0 || up.checks != 1 || up.applies != 0 || !strings.Contains(stdout.String(), "update_available") {
			t.Fatalf("exit=%d stdout=%q stderr=%q", exit, stdout.String(), stderr.String())
		}
	})

	t.Run("checksum mismatch maps to exit 6 protocol_changed", func(t *testing.T) {
		up := &stubUpdater{checkRes: avail, applyErr: updater.ErrChecksumMismatch}
		var stdout, stderr bytes.Buffer
		exit := Execute(context.Background(), Options{
			Mode:       ModeMeta,
			Args:       []string{"update", "-y", "--json"},
			NewGateway: func(config.Paths) Gateway { return &recordingGateway{} },
			Updater:    up,
			Out:        &stdout,
			Err:        &stderr,
		})
		if exit != 6 {
			t.Fatalf("exit=%d, want 6; stdout=%q", exit, stdout.String())
		}
	})

	t.Run("update -h shows help without touching updater", func(t *testing.T) {
		up := &stubUpdater{}
		var stdout, stderr bytes.Buffer
		exit := Execute(context.Background(), Options{
			Mode:       ModeMeta,
			Args:       []string{"update", "-h"},
			NewGateway: func(config.Paths) Gateway { return &recordingGateway{} },
			Updater:    up,
			Out:        &stdout,
			Err:        &stderr,
		})
		if exit != 0 || up.checks != 0 || !strings.Contains(stdout.String(), "--check") {
			t.Fatalf("exit=%d checks=%d stdout=%q", exit, up.checks, stdout.String())
		}
	})
}

func TestUpdateFailuresAreDistinct(t *testing.T) {
	const private = "/srv/private user/ipgw"
	denied := func(target updater.UpdateTarget, system bool) error {
		return &updater.NotWritableError{Target: target, Dir: private, Command: private + "/ipgw-meta", SystemOwned: system}
	}
	for _, tc := range []struct {
		name            string
		err             error
		exit            int
		code            string
		retryable       bool
		reason, target  any
		human, notHuman string
	}{
		{"system install root", denied(updater.TargetInstallRoot, true), 2, "config", false, "not_writable", "install_root",
			"  sudo '" + private + "/ipgw-meta' update\n", "network"},
		{"user command directory", denied(updater.TargetBinDir, false), 2, "config", false, "not_writable", "bin_dir",
			"命令入口目录 '" + private + "'", "sudo"},
		{"standalone", fmt.Errorf("wrapped: %w", denied(updater.TargetProgramDir, false)), 2, "config", false, "not_writable", "program_dir",
			"程序所在目录", "network"},
		{"layout", fmt.Errorf("%w: %s", updater.ErrUnsafeLayout, private), 2, "config", false, "unsafe_layout", nil,
			"官方安装器", private},
		{"installer", errors.Join(updater.ErrInstallFailed, errors.New(private)), 1, "internal", false, "install_failed", nil,
			"与网络无关", private},
		{"verification", updater.ErrChecksumMismatch, 6, "protocol_changed", false, "verification_failed", nil,
			"未通过校验", "gateway"},
		{"network", errors.New("dial tcp: " + private), 3, "network", true, nil, nil,
			"Error: network request failed", private},
		{"canceled", context.Canceled, 130, "network", false, nil, nil,
			"operation canceled", "校验"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := func(args ...string) (int, string, string) {
				up := &stubUpdater{checkRes: updater.CheckResult{UpdateAvailable: true}, applyErr: tc.err}
				var stdout, stderr bytes.Buffer
				exit := Execute(context.Background(), Options{
					Mode: ModeMeta, Args: append([]string{"update", "-y"}, args...), Updater: up,
					NewGateway: func(config.Paths) Gateway { return &recordingGateway{} },
					Out:        &stdout, Err: &stderr,
				})
				return exit, stdout.String(), stderr.String()
			}
			exit, stdout, stderr := run("--json")
			env := decodeSingleEnvelope(t, []byte(stdout))
			wired := env["error"].(map[string]any)
			details := wired["details"].(map[string]any)
			if exit != tc.exit || wired["code"] != tc.code || wired["retryable"] != tc.retryable ||
				details["update_reason"] != tc.reason || details["update_target"] != tc.target {
				t.Fatalf("exit=%d envelope=%s", exit, stdout)
			}
			if strings.Contains(stdout+stderr, "private") {
				t.Fatalf("JSON mode exposed a local path: %s %s", stdout, stderr)
			}
			exit, _, stderr = run()
			if exit != tc.exit || !strings.Contains(stderr, tc.human) || strings.Contains(stderr, tc.notHuman) {
				t.Fatalf("exit=%d stderr=%s", exit, stderr)
			}
		})
	}
}

func TestShellQuoteKeepsPathsSafeToPaste(t *testing.T) {
	for in, want := range map[string]string{
		"/usr/local/bin/ipgw-meta": "/usr/local/bin/ipgw-meta",
		"/srv/校园网/bin":             "/srv/校园网/bin",
		"/srv/a b/$(id)":           "'/srv/a b/$(id)'",
		"/srv/it's":                `'/srv/it'\''s'`,
		"/srv/\x1b[2J":             "'/srv/\ufffd[2J'",
	} {
		if runtime.GOOS == "windows" {
			t.Skip("POSIX shell quoting")
		}
		if got := shellQuote(in); got != want {
			t.Errorf("shellQuote(%q) = %q, want %q", in, got, want)
		}
	}
}
