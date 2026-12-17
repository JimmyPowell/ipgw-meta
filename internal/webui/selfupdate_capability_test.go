package webui

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDetectSelfUpdateCapability(t *testing.T) {
	docker, resolve := detectDockerFn, resolveExecutableFn
	owner, writable := detectLinuxPkgOwnerFn, installDirWritableFn
	goos, arch := selfUpdateGOOS, selfUpdateGOARCH
	t.Cleanup(func() {
		detectDockerFn, resolveExecutableFn = docker, resolve
		detectLinuxPkgOwnerFn, installDirWritableFn = owner, writable
		selfUpdateGOOS, selfUpdateGOARCH = goos, arch
	})
	for _, tc := range []struct {
		name, dir, owner, arch, method, reason, errorText string
		docker, writable, desktop                         bool
	}{
		{name: "docker desktop", docker: true, desktop: true, method: "docker", reason: "docker", errorText: "Docker"},
		{name: "dpkg", dir: "/usr/bin", owner: "deb", arch: "amd64", method: "deb", reason: "managed_by_dpkg", errorText: "deb"},
		{name: "rpm", dir: "/usr/bin", owner: "rpm", arch: "amd64", method: "rpm", reason: "managed_by_rpm", errorText: "rpm"},
		{name: "system directory", dir: "/usr/local/bin", arch: "amd64", method: "manual", reason: "install_dir_not_writable", errorText: "not writable"},
		{name: "user directory", dir: t.TempDir(), arch: "arm64", method: "in_place", writable: true},
		{name: "unsupported desktop", dir: "/usr/bin", arch: "arm64", desktop: true, method: "unsupported", reason: "unsupported_platform", errorText: "no prebuilt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.FromSlash(tc.dir)
			exe := filepath.Join(dir, "ipgw")
			selfUpdateGOOS, selfUpdateGOARCH = "linux", tc.arch
			detectDockerFn = func() bool { return tc.docker }
			resolveExecutableFn = func() (string, error) {
				if tc.docker {
					t.Fatal("resolved path in Docker")
				}
				return exe, nil
			}
			detectLinuxPkgOwnerFn = func(path string) string {
				if path != exe {
					t.Fatal(path)
				}
				return tc.owner
			}
			installDirWritableFn = func(path string) bool {
				if path != dir || tc.owner != "" || tc.method == "unsupported" {
					t.Fatal("unexpected write check", path)
				}
				return tc.writable
			}
			cap := DetectSelfUpdateCapability(tc.desktop)
			if cap != (SelfUpdateCapability{CanSelfUpdate: tc.method == "in_place", UpdateMethod: tc.method, DisabledReason: tc.reason, InstallDir: dir}) {
				t.Fatal(cap)
			}
			if !cap.CanSelfUpdate {
				u := NewSelfUpdater(nil, nil, tc.desktop, nil)
				if _, err := u.Start("ui-v1.2.3"); err == nil || !strings.Contains(err.Error(), tc.errorText) || u.Status().State != UpdateIdle {
					t.Fatal(err, u.Status())
				}
			}
			opts := Options{Gateway: &fakeGateway{}, Store: &fakeStore{}}
			if tc.desktop {
				opts.OnOpenDashboard = func() {}
			}
			srv, err := NewServer(opts)
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			srv.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/system/info", nil))
			var body struct{ Data map[string]any }
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != 200 {
				t.Fatal(err, rec.Code)
			}
			if body.Data["can_self_update"] != cap.CanSelfUpdate || body.Data["update_method"] != tc.method {
				t.Fatal(body.Data)
			}
			for key, want := range map[string]string{"self_update_disabled_reason": tc.reason, "install_dir": dir} {
				value, present := body.Data[key]
				if present != (want != "") || present && value != want {
					t.Fatalf("%s=%v, expected %q", key, value, want)
				}
			}
		})
	}
}

// Exercise the real write probe on a directory that cannot hold private config.
func ordinaryInstallDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(privateTestDir(t), "portable")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Windows inherits the parent DACL. Use a group-writable directory
	// under the private test root for the equivalent distinction on Unix.
	if runtime.GOOS != "windows" {
		if err := os.Chmod(dir, 0o770); err != nil {
			t.Fatal(err)
		}
	}
	if dataDirectoryState(dir) != "invalid" {
		t.Fatal("fixture should fail private config validation")
	}
	return dir
}

func TestSelfUpdateOrdinaryInstallDirectory(t *testing.T) {
	docker, resolve, goos, arch := detectDockerFn, resolveExecutableFn, selfUpdateGOOS, selfUpdateGOARCH
	t.Cleanup(func() {
		detectDockerFn, resolveExecutableFn, selfUpdateGOOS, selfUpdateGOARCH = docker, resolve, goos, arch
	})
	detectDockerFn = func() bool { return false }
	dir := ordinaryInstallDir(t)
	for _, tc := range []struct {
		goos, arch, binary string
		desktop            bool
	}{
		{"windows", "amd64", "ipgw-web.exe", false},
		{"windows", "amd64", "ipgw-gui.exe", true},
		{"darwin", "arm64", "IPGW-Meta.app/Contents/MacOS/ipgw-gui", true},
	} {
		selfUpdateGOOS, selfUpdateGOARCH = tc.goos, tc.arch
		resolveExecutableFn = func() (string, error) { return filepath.Join(dir, tc.binary), nil }
		got := DetectSelfUpdateCapability(tc.desktop)
		if !got.CanSelfUpdate || got.UpdateMethod != "in_place" || got.InstallDir != dir || got.DisabledReason != "" {
			t.Errorf("%s: unexpected update capability %+v", tc.binary, got)
		}
	}
	if state, writable := configDirectoryStatus(dir); state != "invalid" || writable {
		t.Fatal("install check changed the config directory policy")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal("probe left files in the install directory", entries, err)
	}
	if installDirWritableFn("") {
		t.Fatal("empty path fell back to the temporary directory")
	}
	missing := filepath.Join(dir, "missing")
	resolveExecutableFn = func() (string, error) { return filepath.Join(missing, "ipgw-web"), nil }
	if got := DetectSelfUpdateCapability(false); got.CanSelfUpdate || got.DisabledReason != "install_dir_not_writable" {
		t.Fatalf("missing install directory: %+v", got)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatal("probe created a directory", err)
	}
}
