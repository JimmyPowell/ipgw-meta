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
	const root, bin = "/opt/private user/ipgw-meta", "/home/private user/bin"
	quote, admin := "'", "请由管理员确认归属后按原路径更新"
	if runtime.GOOS == "windows" {
		quote, admin = `"`, "在管理员 PowerShell 中按原路径更新"
	}
	quoted := func(path string) string { return quote + path + quote }
	managed := func(target updater.UpdateTarget, dir string) error {
		return &updater.NotWritableError{Target: target, Dir: dir, InstallRoot: root, BinDir: bin}
	}
	standalone := &updater.NotWritableError{Target: updater.TargetProgramDir, Dir: private}
	const unchanged, unconfirmed = "已安装的版本未改动", "无法确认原版本是否已完整恢复"
	const entries = "ipgw -V、ipgw-meta -V 和 ipgw-legacy -V"
	for _, tc := range []struct {
		name            string
		err             error
		exit            int
		code            string
		retryable       bool
		reason, target  any
		human, notHuman []string
	}{
		// The two directories can belong to different users, so both are named
		// and no privileged command is suggested.
		{"install root", managed(updater.TargetInstallRoot, root), 2, "config", false, "not_writable", "install_root",
			[]string{"无法写入安装目录 " + quoted(root), unchanged, "和命令入口目录 " + quoted(bin), admin}, []string{"network", unconfirmed}},
		{"command directory", managed(updater.TargetBinDir, bin), 2, "config", false, "not_writable", "bin_dir",
			[]string{"无法写入命令入口目录 " + quoted(bin), unchanged, "核对安装目录 " + quoted(root), admin}, []string{"network", unconfirmed}},
		{"standalone", fmt.Errorf("wrapped: %w", standalone), 2, "config", false, "not_writable", "program_dir",
			[]string{"程序所在目录 " + quoted(private), unchanged, admin}, []string{"network", "安装目录"}},
		{"permission lost while installing", errors.Join(managed(updater.TargetInstallRoot, root), updater.ErrStateUnconfirmed), 2, "config", false, "not_writable", "install_root",
			[]string{"无法写入安装目录 " + quoted(root), unconfirmed, entries, "恢复文件"}, []string{unchanged, "network"}},
		{"layout", fmt.Errorf("%w: %s", updater.ErrUnsafeLayout, private), 2, "config", false, "unsafe_layout", nil,
			[]string{"官方安装器"}, []string{private, unconfirmed}},
		{"installer not started", errors.Join(updater.ErrInstallFailed, errors.New(private)), 1, "internal", false, "install_failed", nil,
			[]string{"与网络无关"}, []string{private, unconfirmed}},
		{"installer failed", errors.Join(updater.ErrInstallFailed, errors.New(private), updater.ErrStateUnconfirmed), 1, "internal", false, "install_failed", nil,
			[]string{"与网络无关", unconfirmed, entries}, []string{private, unchanged}},
		{"verification", updater.ErrChecksumMismatch, 6, "protocol_changed", false, "verification_failed", nil,
			[]string{"未通过校验"}, []string{"gateway", unconfirmed}},
		{"network", errors.New("dial tcp: " + private), 3, "network", true, nil, nil,
			[]string{"Error: network request failed"}, []string{private, unconfirmed}},
		{"canceled", context.Canceled, 130, "network", false, nil, nil,
			[]string{"operation canceled"}, []string{"校验", unconfirmed}},
		{"canceled while installing", errors.Join(context.Canceled, updater.ErrStateUnconfirmed), 130, "network", false, nil, nil,
			[]string{"operation canceled", unconfirmed, entries}, []string{unchanged}},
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
			if exit != tc.exit {
				t.Fatalf("exit=%d stderr=%s", exit, stderr)
			}
			for _, want := range tc.human {
				if !strings.Contains(stderr, want) {
					t.Errorf("missing %q in %s", want, stderr)
				}
			}
			for _, unwanted := range append(tc.notHuman, "sudo") {
				if strings.Contains(stderr, unwanted) {
					t.Errorf("unexpected %q in %s", unwanted, stderr)
				}
			}
		})
	}
}

func TestShellQuoteKeepsPathsSafeToPaste(t *testing.T) {
	cases := map[string]string{
		"/usr/local/bin/ipgw-meta": "/usr/local/bin/ipgw-meta",
		"/srv/校园网/bin":             "/srv/校园网/bin",
		"/srv/a b/$(id)":           "'/srv/a b/$(id)'",
		"/srv/it's":                `'/srv/it'\''s'`,
		"/srv/\x1b[2J":             "'/srv/\ufffd[2J'",
	}
	if runtime.GOOS == "windows" {
		cases = map[string]string{
			`C:\Users\20260001\ipgw-meta`: `C:\Users\20260001\ipgw-meta`,
			`C:\Program Files\ipgw-meta`:  `"C:\Program Files\ipgw-meta"`,
			"C:\\a\x1b[2J":                "\"C:\\a\ufffd[2J\"",
		}
	}
	for in, want := range cases {
		if got := shellQuote(in); got != want {
			t.Errorf("shellQuote(%q) = %q, want %q", in, got, want)
		}
	}
}
