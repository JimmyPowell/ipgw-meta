//go:build linux || darwin

package installtest

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const testToken = "ipgw-meta-install-test"

type testBundle struct {
	path    string
	sha256  string
	version string
}

type unixFixture struct {
	root      string
	script    string
	home      string
	config    string
	install   string
	bin       string
	stubDir   string
	tempDir   string
	tokenFile string
}

func newUnixFixture(t *testing.T) *unixFixture {
	t.Helper()
	rawRoot := t.TempDir()
	root, err := filepath.EvalSymlinks(rawRoot)
	if err != nil {
		t.Fatalf("resolve private test root: %v", err)
	}
	if err := os.Chmod(root, 0o700); err != nil {
		t.Fatalf("make test root private: %v", err)
	}
	repoRoot := findRepoRoot(t)
	home := filepath.Join(root, "home")
	config := filepath.Join(root, "config")
	if runtime.GOOS == "darwin" {
		config = filepath.Join(home, "Library", "Application Support")
	}
	f := &unixFixture{
		root:      root,
		script:    filepath.Join(repoRoot, "install.sh"),
		home:      home,
		config:    config,
		install:   filepath.Join(root, "install"),
		bin:       filepath.Join(root, "bin"),
		stubDir:   filepath.Join(root, "stub-bin"),
		tempDir:   filepath.Join(root, "tmp"),
		tokenFile: filepath.Join(root, ".ipgw-install-test-token"),
	}
	for _, dir := range []string{f.home, f.stubDir, f.tempDir} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatalf("create fixture directory %s: %v", dir, err)
		}
	}
	if err := os.WriteFile(f.tokenFile, []byte(testToken), 0o600); err != nil {
		t.Fatalf("write installer test token: %v", err)
	}
	curlStub := filepath.Join(f.stubDir, "curl")
	if err := os.WriteFile(curlStub, []byte("#!/bin/sh\n: > curl-called\nexit 97\n"), 0o700); err != nil {
		t.Fatalf("write curl tripwire: %v", err)
	}
	return f
}

func findRepoRoot(t *testing.T) string {
	t.Helper()
	current, err := os.Getwd()
	if err != nil {
		t.Fatalf("resolve installer test working directory: %v", err)
	}
	for {
		if info, statErr := os.Stat(filepath.Join(current, "install.sh")); statErr == nil && !info.IsDir() {
			if moduleInfo, moduleErr := os.Stat(filepath.Join(current, "go.mod")); moduleErr == nil && !moduleInfo.IsDir() {
				return current
			}
		}
		parent := filepath.Dir(current)
		if parent == current {
			t.Fatal("could not locate repository root from installer test working directory")
		}
		current = parent
	}
}

func (f *unixFixture) environment(overrides map[string]string) []string {
	values := map[string]string{
		"HOME":                    f.home,
		"PATH":                    f.stubDir + ":/usr/bin:/bin:/usr/sbin:/sbin",
		"XDG_CONFIG_HOME":         f.config,
		"TMPDIR":                  f.tempDir,
		"LC_ALL":                  "C",
		"HTTP_PROXY":              "http://127.0.0.1:1",
		"HTTPS_PROXY":             "http://127.0.0.1:1",
		"ALL_PROXY":               "http://127.0.0.1:1",
		"http_proxy":              "http://127.0.0.1:1",
		"https_proxy":             "http://127.0.0.1:1",
		"all_proxy":               "http://127.0.0.1:1",
		"NO_PROXY":                "",
		"no_proxy":                "",
		"IPGW_INSTALL_TEST_ROOT":  f.root,
		"IPGW_INSTALL_TEST_TOKEN": testToken,
	}
	for name, value := range overrides {
		values[name] = value
	}
	env := make([]string, 0, len(values))
	for name, value := range values {
		env = append(env, name+"="+value)
	}
	return env
}

func (f *unixFixture) run(t *testing.T, args []string, overrides map[string]string) (string, error) {
	t.Helper()
	cmd := exec.Command("bash", append([]string{f.script}, args...)...)
	cmd.Dir = f.root
	cmd.Env = f.environment(overrides)
	output, err := cmd.CombinedOutput()
	return string(output), err
}

func (f *unixFixture) installBundle(t *testing.T, bundle testBundle, failpoint, rollbackFailpoint string) (string, error) {
	t.Helper()
	overrides := map[string]string{}
	if failpoint != "" {
		overrides["IPGW_INSTALL_TEST_FAILPOINT"] = failpoint
	}
	if rollbackFailpoint != "" {
		overrides["IPGW_INSTALL_TEST_ROLLBACK_FAILPOINT"] = rollbackFailpoint
	}
	return f.run(t, []string{
		"--bundle", bundle.path,
		"--bundle-sha256", bundle.sha256,
		"--version", bundle.version,
		"--install-root", f.install,
		"--bin-dir", f.bin,
	}, overrides)
}

func buildBundle(t *testing.T, root, version, extraName string) testBundle {
	t.Helper()
	return buildBundleWithEntries(t, root, version, extraName, nil)
}

func buildBundleWithEntries(t *testing.T, root, version, extraName string, entryContents map[string][]byte) testBundle {
	t.Helper()
	target := runtime.GOOS + "-" + runtime.GOARCH
	entryNames := []string{"ipgw", "ipgw-meta", "ipgw-legacy"}
	contents := make(map[string][]byte)
	for _, name := range entryNames {
		contents[name] = []byte(fmt.Sprintf(
			"#!/bin/sh\nif [ \"${1:-}\" = \"--version\" ]; then printf 'IPGW-Meta %%s\\n' '%s'; exit 0; fi\nprintf '%%s\\n' '%s %s'\n",
			version, name, version,
		))
	}
	for name, content := range entryContents {
		contents[name] = content
	}
	contents["LICENSE"] = []byte("synthetic installer test license\n")
	contents["launcher-default.yaml"] = []byte("schema_version: 1\nmode: meta\ncohort: new-install\n")

	entryHash := make(map[string]string)
	for _, name := range entryNames {
		entryHash[name] = hashBytes(contents[name])
	}
	contents["bundle-manifest.json"] = []byte(fmt.Sprintf(`{
  "schema_version": 1,
  "product": "ipgw-meta",
  "module": "github.com/UnbalancedCat/ipgw-meta",
  "version": "%s",
  "platform": "%s",
  "entries": [
    {"path": "ipgw", "sha256": "%s", "size": %d},
    {"path": "ipgw-meta", "sha256": "%s", "size": %d},
    {"path": "ipgw-legacy", "sha256": "%s", "size": %d}
  ],
  "launcher_default": "meta",
  "layout": "versioned-bundle-v1",
  "self_update": false,
  "uninstall": {"remove_all_three_entries": true, "preserve_user_config": true}
}
`, version, target,
		entryHash["ipgw"], len(contents["ipgw"]),
		entryHash["ipgw-meta"], len(contents["ipgw-meta"]),
		entryHash["ipgw-legacy"], len(contents["ipgw-legacy"]),
	))
	checksumNames := []string{"ipgw", "ipgw-meta", "ipgw-legacy", "LICENSE", "launcher-default.yaml", "bundle-manifest.json"}
	var checksums strings.Builder
	for _, name := range checksumNames {
		fmt.Fprintf(&checksums, "%s  %s\n", hashBytes(contents[name]), name)
	}
	contents["SHA256SUMS"] = []byte(checksums.String())

	archivePath := filepath.Join(root, strings.ReplaceAll(version, "/", "-")+"-bundle.tar.gz")
	archive, err := os.OpenFile(archivePath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatalf("create synthetic bundle: %v", err)
	}
	gzipWriter := gzip.NewWriter(archive)
	gzipWriter.ModTime = time.Unix(0, 0)
	tarWriter := tar.NewWriter(gzipWriter)
	memberNames := []string{"ipgw", "ipgw-meta", "ipgw-legacy", "LICENSE", "launcher-default.yaml", "bundle-manifest.json", "SHA256SUMS"}
	if extraName != "" {
		contents[extraName] = []byte("unexpected\n")
		memberNames = append(memberNames, extraName)
	}
	for _, name := range memberNames {
		mode := int64(0o644)
		if name == "ipgw" || name == "ipgw-meta" || name == "ipgw-legacy" {
			mode = 0o755
		}
		header := &tar.Header{
			Name:     name,
			Mode:     mode,
			Size:     int64(len(contents[name])),
			Typeflag: tar.TypeReg,
			ModTime:  time.Unix(0, 0),
		}
		if err := tarWriter.WriteHeader(header); err != nil {
			t.Fatalf("write synthetic member header %s: %v", name, err)
		}
		if _, err := tarWriter.Write(contents[name]); err != nil {
			t.Fatalf("write synthetic member %s: %v", name, err)
		}
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatalf("close synthetic tar: %v", err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatalf("close synthetic gzip: %v", err)
	}
	if err := archive.Close(); err != nil {
		t.Fatalf("close synthetic bundle: %v", err)
	}
	archiveBytes, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatalf("read synthetic bundle: %v", err)
	}
	return testBundle{path: archivePath, sha256: hashBytes(archiveBytes), version: version}
}

func hashBytes(value []byte) string {
	sum := sha256.Sum256(value)
	return fmt.Sprintf("%x", sum[:])
}

func readUnixBundleEntry(t *testing.T, bundle, name string) []byte {
	t.Helper()
	archive, err := os.Open(bundle)
	if err != nil {
		t.Fatalf("open Unix bundle: %v", err)
	}
	defer archive.Close()
	uncompressed, err := gzip.NewReader(archive)
	if err != nil {
		t.Fatalf("decompress Unix bundle: %v", err)
	}
	defer uncompressed.Close()
	entries := tar.NewReader(uncompressed)
	for {
		entry, err := entries.Next()
		if err == io.EOF {
			t.Fatalf("Unix bundle does not contain %s", name)
		}
		if err != nil {
			t.Fatalf("read Unix bundle header: %v", err)
		}
		if entry.Name != name {
			continue
		}
		content, err := io.ReadAll(entries)
		if err != nil {
			t.Fatalf("read Unix bundle entry %s: %v", name, err)
		}
		return content
	}
}

func unixUpgradeBundle(t *testing.T, f *unixFixture, fallbackVersion string) testBundle {
	t.Helper()
	if !nativeInstallArtifactConfigured() {
		return buildBundle(t, f.root, fallbackVersion, "")
	}
	asset := prepareNativeInstallAsset(t, f.root)
	f.script = asset.installerPath
	return testBundle{path: asset.bundlePath, sha256: asset.bundleSHA256, version: asset.version}
}

func unixRejectionBundle(t *testing.T, f *unixFixture, extraName string) testBundle {
	t.Helper()
	version := "v1.0.0"
	if nativeInstallArtifactConfigured() {
		asset := prepareNativeInstallAsset(t, f.root)
		f.script = asset.installerPath
		version = asset.version
	}
	return buildBundle(t, f.root, version, extraName)
}

func writeUnixLegacyLauncherSentinel(t *testing.T, f *unixFixture) []byte {
	t.Helper()
	path := filepath.Join(f.config, "ipgw-meta", "launcher.yaml")
	content := []byte("schema_version: 1\nmode: legacy\ncohort: native-preserve-test\n")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("write non-default launcher sentinel: %v", err)
	}
	assertMode(t, path, 0o600)
	return mustReadFile(t, path)
}

func unixVersionEntries(t *testing.T, f *unixFixture) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(f.install, "versions"))
	if err != nil {
		t.Fatalf("read installed version entries: %v", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func assertUnixVersionEntries(t *testing.T, f *unixFixture, want []string) {
	t.Helper()
	got := unixVersionEntries(t, f)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("installed version entries changed across rollback: got %v, want %v", got, want)
	}
}

func TestNativeReleaseAssetSmoke(t *testing.T) {
	if !nativeInstallArtifactConfigured() {
		if nativeInstallArtifactRequired() {
			t.Fatal("native install artifact is required but not configured")
		}
		t.Skip("native install artifact is not configured")
	}

	t.Run("fresh install and launcher default", func(t *testing.T) {
		f := newUnixFixture(t)
		asset := prepareNativeInstallAsset(t, f.root)
		t.Log(nativeAssetDescription(asset))
		f.script = asset.installerPath
		candidate := testBundle{path: asset.bundlePath, sha256: asset.bundleSHA256, version: asset.version}
		if output, err := f.installBundle(t, candidate, "", ""); err != nil {
			t.Fatalf("fresh native release-asset install failed: %v\n%s", err, output)
		}
		assertInstalledVersion(t, f, candidate.version)
		assertInstalledModes(t, f)
		launcher := mustReadFile(t, filepath.Join(f.config, "ipgw-meta", "launcher.yaml"))
		assertFreshLauncherState(t, launcher)
		assertNoTransactionArtifacts(t, f)
		if _, err := os.Stat(filepath.Join(f.root, "curl-called")); !os.IsNotExist(err) {
			t.Fatal("native release-asset offline install invoked the curl tripwire")
		}
		if output, err := f.run(t, []string{"--uninstall", "--install-root", f.install, "--bin-dir", f.bin}, nil); err != nil {
			t.Fatalf("uninstall packaged CLI: %v\n%s", err, output)
		}
		for _, path := range []string{f.install, filepath.Join(f.bin, "ipgw"), filepath.Join(f.bin, "ipgw-meta"), filepath.Join(f.bin, "ipgw-legacy")} {
			if _, err := os.Lstat(path); !os.IsNotExist(err) {
				t.Fatalf("packaged uninstall left %s: %v", path, err)
			}
		}
		if string(mustReadFile(t, filepath.Join(f.config, "ipgw-meta", "launcher.yaml"))) != string(launcher) {
			t.Fatal("packaged uninstall changed launcher configuration")
		}
		if _, err := os.Stat(filepath.Join(f.root, "curl-called")); !os.IsNotExist(err) {
			t.Fatal("packaged offline uninstall invoked the curl tripwire")
		}
	})

	t.Run("upgrade preserves launcher", func(t *testing.T) {
		f := newUnixFixture(t)
		baseline := buildBundle(t, f.root, "native-baseline", "")
		if output, err := f.installBundle(t, baseline, "", ""); err != nil {
			t.Fatalf("prepare native upgrade baseline: %v\n%s", err, output)
		}
		oldActive := mustReadlink(t, filepath.Join(f.install, "active"))
		launcherBefore := writeUnixLegacyLauncherSentinel(t, f)
		candidate := unixUpgradeBundle(t, f, "unused")
		if candidate.version == baseline.version {
			t.Fatal("native candidate version must differ from the upgrade baseline")
		}
		if output, err := f.installBundle(t, candidate, "", ""); err != nil {
			t.Fatalf("native release-asset upgrade failed: %v\n%s", err, output)
		}
		assertInstalledVersion(t, f, candidate.version)
		if active := mustReadlink(t, filepath.Join(f.install, "active")); active == oldActive {
			t.Fatal("native release-asset upgrade did not switch active atomically")
		}
		launcherAfter := mustReadFile(t, filepath.Join(f.config, "ipgw-meta", "launcher.yaml"))
		if string(launcherAfter) != string(launcherBefore) {
			t.Fatal("native release-asset upgrade changed launcher selection")
		}
		assertNoTransactionArtifacts(t, f)
	})

	t.Run("basic rollback restores baseline", func(t *testing.T) {
		f := newUnixFixture(t)
		baseline := buildBundle(t, f.root, "native-baseline", "")
		if output, err := f.installBundle(t, baseline, "", ""); err != nil {
			t.Fatalf("prepare native rollback baseline: %v\n%s", err, output)
		}
		oldActive := mustReadlink(t, filepath.Join(f.install, "active"))
		oldLauncher := writeUnixLegacyLauncherSentinel(t, f)
		oldVersions := unixVersionEntries(t, f)
		candidate := unixUpgradeBundle(t, f, "unused")
		output, err := f.installBundle(t, candidate, "before_commit", "")
		if err == nil {
			t.Fatalf("native release-asset rollback probe unexpectedly committed:\n%s", output)
		}
		if !strings.Contains(output, "installer test failpoint triggered: before_commit") {
			t.Fatalf("native rollback did not reach before_commit failpoint:\n%s", output)
		}
		if active := mustReadlink(t, filepath.Join(f.install, "active")); active != oldActive {
			t.Fatal("native release-asset rollback did not restore active")
		}
		if launcher := mustReadFile(t, filepath.Join(f.config, "ipgw-meta", "launcher.yaml")); string(launcher) != string(oldLauncher) {
			t.Fatal("native release-asset rollback changed launcher selection")
		}
		assertInstalledVersion(t, f, baseline.version)
		assertUnixVersionEntries(t, f, oldVersions)
		assertNoTransactionArtifacts(t, f)
	})
}

func TestNativeManagedPathUpdate(t *testing.T) {
	f := newUnixFixture(t)
	baseline := buildBundleWithEntries(t, f.root, testUpdateCurrent, "", map[string][]byte{
		"ipgw":      nativeManagedLauncher(t, f.root, f.script, "ipgw", readUnixBundleEntry),
		"ipgw-meta": nativeUpdaterHelper(t),
	})
	if output, err := f.installBundle(t, baseline, "", ""); err != nil {
		t.Fatalf("install running updater fixture: %v\n%s", err, output)
	}
	active := filepath.Join(f.install, "active")
	oldActive := mustReadlink(t, active)
	candidate := buildBundle(t, f.root, testUpdateTarget, "")
	staleUpdate := map[string]string{
		"IPGW_MANAGED_UPDATE": "1",
		"IPGW_MANAGED_ACTIVE": "0000000000000000-20000101000000-0",
	}
	if output, err := f.installBundleWithOverrides(t, candidate, staleUpdate); err == nil ||
		!strings.Contains(output, "active CLI version changed") {
		t.Fatalf("installer did not reject a stale generation: %v\n%s", err, output)
	}
	if got := mustReadlink(t, active); got != oldActive {
		t.Fatalf("stale update moved active to %q, want %q", got, oldActive)
	}
	assertNoTransactionArtifacts(t, f)
	environment := nativeUpdateServer(t, f.root, f.script, candidate.path, candidate.sha256)
	environment["PATH"] = f.bin + ":" + f.stubDir + ":/usr/bin:/bin:/usr/sbin:/sbin"
	runNativeManagedUpdate(t, f.root, f.environment(environment))
	if got := mustReadlink(t, active); got == oldActive {
		t.Fatalf("self-update left active pointing to %q", got)
	}
	assertInstalledVersion(t, f, candidate.version)
	for _, name := range []string{"ipgw", "ipgw-meta", "ipgw-legacy"} {
		if got, want := mustReadlink(t, filepath.Join(f.bin, name)), filepath.Join(active, name); got != want {
			t.Fatalf("published entry %s points to %q, want %q", name, got, want)
		}
	}
	assertNoTransactionArtifacts(t, f)
}

func TestLauncherPathOrder(t *testing.T) {
	for _, oldFirst := range []bool{true, false} {
		t.Run(fmt.Sprintf("oldFirst=%v", oldFirst), func(t *testing.T) {
			f := newUnixFixture(t)
			old := filepath.Join(f.stubDir, "ipgw")
			if err := os.WriteFile(old, []byte("#!/bin/sh\n: > old-called\nexit 97\n"), 0o700); err != nil {
				t.Fatal(err)
			}
			path := f.stubDir + ":" + f.bin
			if !oldFirst {
				path = f.bin + ":" + f.stubDir
			}
			bundle := buildBundle(t, f.root, "v1.0.0", "")
			output, err := f.installBundleWithOverrides(t, bundle, map[string]string{"PATH": path + ":/usr/bin:/bin:/usr/sbin:/sbin"})
			if err != nil || strings.Contains(output, "PATH shadowing") != oldFirst {
				t.Fatalf("unexpected PATH result: %v\n%s", err, output)
			}
			if oldFirst {
				for _, want := range []string{old, filepath.Join(f.bin, "ipgw"), "export PATH=", "command -v ipgw"} {
					if !strings.Contains(output, want) {
						t.Fatalf("missing %q in %q", want, output)
					}
				}
			}
			if _, err := os.Stat(filepath.Join(f.root, "old-called")); !os.IsNotExist(err) {
				t.Fatal("installer executed the previous launcher")
			}
			assertInstalledVersion(t, f, bundle.version)
			assertNoTransactionArtifacts(t, f)
		})
	}
}

func TestOfflineFreshInstallAndUpgrade(t *testing.T) {
	f := newUnixFixture(t)
	v1 := buildBundle(t, f.root, "v1.0.0", "")
	if output, err := f.installBundle(t, v1, "", ""); err != nil {
		t.Fatalf("fresh offline install failed: %v\n%s", err, output)
	}
	assertInstalledVersion(t, f, v1.version)
	assertInstalledModes(t, f)
	launcherDefault := mustReadFile(t, filepath.Join(f.config, "ipgw-meta", "launcher.yaml"))
	assertFreshLauncherState(t, launcherDefault)
	launcherBefore := writeUnixLegacyLauncherSentinel(t, f)
	assertNoTransactionArtifacts(t, f)
	if _, err := os.Stat(filepath.Join(f.root, "curl-called")); !os.IsNotExist(err) {
		t.Fatal("offline install invoked the curl tripwire")
	}

	oldActive := mustReadlink(t, filepath.Join(f.install, "active"))
	v2 := unixUpgradeBundle(t, f, "v1.1.0")
	if output, err := f.installBundle(t, v2, "", ""); err != nil {
		t.Fatalf("offline upgrade failed: %v\n%s", err, output)
	}
	assertInstalledVersion(t, f, v2.version)
	if newActive := mustReadlink(t, filepath.Join(f.install, "active")); newActive == oldActive {
		t.Fatal("upgrade did not atomically select a new version directory")
	}
	launcherAfter := mustReadFile(t, filepath.Join(f.config, "ipgw-meta", "launcher.yaml"))
	if string(launcherAfter) != string(launcherBefore) {
		t.Fatal("upgrade changed the existing launcher selection")
	}
	assertNoTransactionArtifacts(t, f)
}

func TestForwardFailpointsRestorePreviousInstall(t *testing.T) {
	points := []string{
		"after_verified_stage",
		"after_version_publish",
		"after_old_active_detach",
		"after_active_switch",
		"after_entry_1",
		"after_entry_2",
		"after_launcher_publish",
		"after_path_update",
		"before_commit",
	}
	for _, point := range points {
		t.Run(point, func(t *testing.T) {
			f := newUnixFixture(t)
			v1 := buildBundle(t, f.root, "v1.0.0", "")
			if output, err := f.installBundle(t, v1, "", ""); err != nil {
				t.Fatalf("prepare previous install: %v\n%s", err, output)
			}
			oldActive := mustReadlink(t, filepath.Join(f.install, "active"))
			oldLauncher := writeUnixLegacyLauncherSentinel(t, f)
			oldVersions := unixVersionEntries(t, f)
			v2 := unixUpgradeBundle(t, f, "v1.1.0")
			output, err := f.installBundle(t, v2, point, "")
			if err == nil {
				t.Fatalf("failpoint %s unexpectedly committed:\n%s", point, output)
			}
			if !strings.Contains(output, "installer test failpoint triggered: "+point) {
				t.Fatalf("installer did not reach failpoint %s:\n%s", point, output)
			}
			if active := mustReadlink(t, filepath.Join(f.install, "active")); active != oldActive {
				t.Fatalf("failpoint %s did not restore the previous active link", point)
			}
			if launcher := mustReadFile(t, filepath.Join(f.config, "ipgw-meta", "launcher.yaml")); string(launcher) != string(oldLauncher) {
				t.Fatalf("failpoint %s changed the launcher selection", point)
			}
			assertInstalledVersion(t, f, v1.version)
			assertUnixVersionEntries(t, f, oldVersions)
			assertNoTransactionArtifacts(t, f)
		})
	}
}

func TestRollbackFailpointsPreserveRecoveryMaterials(t *testing.T) {
	tests := []struct {
		point     string
		expectNew bool
	}{
		{point: "before_restore_entry_1", expectNew: true},
		{point: "before_restore_active", expectNew: true},
		{point: "before_remove_new_version", expectNew: false},
	}
	for _, test := range tests {
		t.Run(test.point, func(t *testing.T) {
			f := newUnixFixture(t)
			v1 := buildBundle(t, f.root, "v1.0.0", "")
			if output, err := f.installBundle(t, v1, "", ""); err != nil {
				t.Fatalf("prepare previous install: %v\n%s", err, output)
			}
			v2 := unixUpgradeBundle(t, f, "v1.1.0")
			output, err := f.installBundle(t, v2, "before_commit", test.point)
			if err == nil {
				t.Fatalf("rollback failpoint %s unexpectedly committed:\n%s", test.point, output)
			}
			if !strings.Contains(output, "recovery materials remain") {
				t.Fatalf("rollback failpoint did not report preserved recovery materials:\n%s", output)
			}
			if !strings.Contains(output, "installer test failpoint triggered: before_commit") ||
				!strings.Contains(output, "installer rollback failpoint triggered: "+test.point) {
				t.Fatalf("installer did not reach the requested forward and rollback failpoints:\n%s", output)
			}
			expectedVersion := v1.version
			if test.expectNew {
				expectedVersion = v2.version
			}
			assertInstalledVersion(t, f, expectedVersion)
			assertRecoveryArtifacts(t, f)
		})
	}
}

func TestInstallRejectsReadOnlyTargetBeforeDownload(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write to a directory without write permission bits")
	}
	const downloadCommand = "curl -fsSL https://github.com/UnbalancedCat/ipgw-meta/releases/latest/download/install.sh"
	for _, target := range []string{"install root", "binary directory"} {
		t.Run(target, func(t *testing.T) {
			f := newUnixFixture(t)
			ancestor := f.install
			if target == "binary directory" {
				ancestor = f.bin
				f.bin = filepath.Join(ancestor, "missing", "bin")
			}
			if err := os.Mkdir(ancestor, 0o500); err != nil {
				t.Fatalf("create read-only directory: %v", err)
			}
			output, err := f.run(t, []string{"--install-root", f.install, "--bin-dir", f.bin}, map[string]string{
				"IPGW_INSTALL_TEST_ROOT":  "",
				"IPGW_INSTALL_TEST_TOKEN": "",
			})
			if _, err := os.Stat(filepath.Join(f.root, "curl-called")); !os.IsNotExist(err) {
				t.Fatalf("installer reached curl before rejecting a read-only %s: %v\n%s", target, err, output)
			}
			if exitErr, ok := err.(*exec.ExitError); !ok || exitErr.ExitCode() != 1 {
				t.Fatalf("installer returned %v, want exit code 1\n%s", err, output)
			}
			for _, want := range []string{
				ancestor,
				"not writable",
				downloadCommand + ` | bash -s -- --install-root "$HOME/.local/share/ipgw-meta" --bin-dir "$HOME/.local/bin"`,
				downloadCommand + " | sudo bash",
			} {
				if !strings.Contains(output, want) {
					t.Errorf("installer did not print %q:\n%s", want, output)
				}
			}
		})
	}
}

func TestInstallNormalizesTMPDIRTrailingSlash(t *testing.T) {
	f := newUnixFixture(t)
	bundle := buildBundle(t, f.root, "v1.0.0", "")
	tempDir := f.tempDir
	if runtime.GOOS == "darwin" && (strings.HasPrefix(tempDir, "/private/var/") || strings.HasPrefix(tempDir, "/private/tmp/")) {
		tempDir = strings.TrimPrefix(tempDir, "/private")
	}
	output, err := f.installBundleWithOverrides(t, bundle, map[string]string{
		"IPGW_INSTALL_TEST_ROOT":  "",
		"IPGW_INSTALL_TEST_TOKEN": "",
		"TMPDIR":                  tempDir + "///",
	})
	if err != nil {
		t.Fatalf("install with trailing slashes in TMPDIR: %v\n%s", err, output)
	}
	assertInstalledVersion(t, f, bundle.version)
}

func TestOfflineInputPathAndPermissionRejections(t *testing.T) {
	t.Run("missing checksum has no target side effects", func(t *testing.T) {
		f := newUnixFixture(t)
		bundle := unixRejectionBundle(t, f, "")
		output, err := f.run(t, []string{
			"--bundle", bundle.path,
			"--version", bundle.version,
			"--install-root", f.install,
			"--bin-dir", f.bin,
		}, nil)
		if err == nil {
			t.Fatalf("missing checksum unexpectedly succeeded:\n%s", output)
		}
		assertTargetsAbsent(t, f)
	})

	t.Run("wrong outer checksum", func(t *testing.T) {
		f := newUnixFixture(t)
		bundle := unixRejectionBundle(t, f, "")
		bundle.sha256 = strings.Repeat("0", 64)
		if output, err := f.installBundle(t, bundle, "", ""); err == nil {
			t.Fatalf("wrong outer checksum unexpectedly succeeded:\n%s", output)
		}
		assertTargetsAbsent(t, f)
	})

	t.Run("group writable source", func(t *testing.T) {
		f := newUnixFixture(t)
		bundle := unixRejectionBundle(t, f, "")
		if err := os.Chmod(bundle.path, 0o660); err != nil {
			t.Fatalf("make source group writable: %v", err)
		}
		if output, err := f.installBundle(t, bundle, "", ""); err == nil {
			t.Fatalf("group-writable source unexpectedly succeeded:\n%s", output)
		}
		assertTargetsAbsent(t, f)
	})

	t.Run("world writable source", func(t *testing.T) {
		f := newUnixFixture(t)
		bundle := unixRejectionBundle(t, f, "")
		if err := os.Chmod(bundle.path, 0o606); err != nil {
			t.Fatalf("make source world writable: %v", err)
		}
		if output, err := f.installBundle(t, bundle, "", ""); err == nil {
			t.Fatalf("world-writable source unexpectedly succeeded:\n%s", output)
		}
		assertTargetsAbsent(t, f)
	})

	t.Run("symbolic link source", func(t *testing.T) {
		f := newUnixFixture(t)
		bundle := unixRejectionBundle(t, f, "")
		linkPath := filepath.Join(f.root, "bundle-link.tar.gz")
		if err := os.Symlink(bundle.path, linkPath); err != nil {
			t.Fatalf("create source symlink: %v", err)
		}
		bundle.path = linkPath
		if output, err := f.installBundle(t, bundle, "", ""); err == nil {
			t.Fatalf("symbolic-link source unexpectedly succeeded:\n%s", output)
		}
		assertTargetsAbsent(t, f)
	})

	t.Run("symbolic link source ancestor", func(t *testing.T) {
		f := newUnixFixture(t)
		bundle := unixRejectionBundle(t, f, "")
		realParent := filepath.Join(f.root, "source-real")
		if err := os.Mkdir(realParent, 0o700); err != nil {
			t.Fatalf("create real source directory: %v", err)
		}
		realBundle := filepath.Join(realParent, filepath.Base(bundle.path))
		if err := os.Rename(bundle.path, realBundle); err != nil {
			t.Fatalf("move source behind symlink: %v", err)
		}
		linkParent := filepath.Join(f.root, "source-link")
		if err := os.Symlink(realParent, linkParent); err != nil {
			t.Fatalf("create source ancestor symlink: %v", err)
		}
		bundle.path = filepath.Join(linkParent, filepath.Base(realBundle))
		if output, err := f.installBundle(t, bundle, "", ""); err == nil {
			t.Fatalf("symbolic-link source ancestor unexpectedly succeeded:\n%s", output)
		}
		assertTargetsAbsent(t, f)
	})

	t.Run("overlapping targets", func(t *testing.T) {
		f := newUnixFixture(t)
		bundle := unixRejectionBundle(t, f, "")
		overlapBin := filepath.Join(f.install, "bin")
		output, err := f.run(t, []string{
			"--bundle", bundle.path,
			"--bundle-sha256", bundle.sha256,
			"--version", bundle.version,
			"--install-root", f.install,
			"--bin-dir", overlapBin,
		}, nil)
		if err == nil {
			t.Fatalf("overlapping targets unexpectedly succeeded:\n%s", output)
		}
		assertTargetsAbsent(t, f)
	})

	t.Run("symbolic link target ancestor", func(t *testing.T) {
		f := newUnixFixture(t)
		bundle := unixRejectionBundle(t, f, "")
		realParent := filepath.Join(f.root, "redirect")
		if err := os.Mkdir(realParent, 0o700); err != nil {
			t.Fatalf("create redirect target: %v", err)
		}
		linkParent := filepath.Join(f.root, "linked-target")
		if err := os.Symlink(realParent, linkParent); err != nil {
			t.Fatalf("create target ancestor symlink: %v", err)
		}
		linkedInstall := filepath.Join(linkParent, "install")
		output, err := f.run(t, []string{
			"--bundle", bundle.path,
			"--bundle-sha256", bundle.sha256,
			"--version", bundle.version,
			"--install-root", linkedInstall,
			"--bin-dir", f.bin,
		}, nil)
		if err == nil {
			t.Fatalf("symbolic-link target ancestor unexpectedly succeeded:\n%s", output)
		}
		if _, err := os.Stat(filepath.Join(realParent, "install")); !os.IsNotExist(err) {
			t.Fatal("target ancestor rejection mutated the symlink destination")
		}
	})

	t.Run("test token mismatch", func(t *testing.T) {
		f := newUnixFixture(t)
		bundle := unixRejectionBundle(t, f, "")
		output, err := f.installBundleWithOverrides(t, bundle, map[string]string{
			"IPGW_INSTALL_TEST_TOKEN": "wrong-token",
		})
		if err == nil {
			t.Fatalf("mismatched test token unexpectedly succeeded:\n%s", output)
		}
		assertTargetsAbsent(t, f)
	})

	t.Run("unexpected archive member", func(t *testing.T) {
		f := newUnixFixture(t)
		bundle := unixRejectionBundle(t, f, "unexpected-member")
		if output, err := f.installBundle(t, bundle, "", ""); err == nil {
			t.Fatalf("archive with an extra member unexpectedly succeeded:\n%s", output)
		}
		assertTargetsAbsent(t, f)
	})
}

func TestUnixInstallerUninstall(t *testing.T) {
	t.Run("refuses the wrong binary directory for an older installation", func(t *testing.T) {
		f := newUnixFixture(t)
		bundle := buildBundle(t, f.root, "v1.8.0-test", "")
		if output, err := f.installBundle(t, bundle, "", ""); err != nil {
			t.Fatalf("install legacy fixture baseline: %v\n%s", err, output)
		}
		activePath := filepath.Join(f.install, "active")
		oldActive := mustReadlink(t, activePath)
		if err := os.Remove(filepath.Join(f.install, oldActive, ".ipgw-meta-layout")); err != nil {
			t.Fatalf("remove receipt from older installation fixture: %v", err)
		}
		output, err := f.run(t, []string{"--uninstall", "--install-root", f.install, "--bin-dir", f.stubDir}, nil)
		if err == nil || !strings.Contains(output, "use the original CLI install root and binary directory") {
			t.Fatalf("uninstall did not reject the wrong directory: %v\n%s", err, output)
		}
		if got := mustReadlink(t, activePath); got != oldActive {
			t.Fatalf("uninstall moved active to %q, want %q", got, oldActive)
		}
		assertInstalledVersion(t, f, bundle.version)
		if output, err := f.run(t, []string{"--uninstall", "--install-root", f.install, "--bin-dir", f.bin}, nil); err != nil {
			t.Fatalf("uninstall from the original directories: %v\n%s", err, output)
		}
		if _, err := os.Lstat(activePath); !os.IsNotExist(err) {
			t.Fatalf("active survived uninstall from the original directories: %v", err)
		}
	})

	t.Run("removes managed entries and install root while preserving config and unrelated files", func(t *testing.T) {
		f := newUnixFixture(t)
		bundle := buildBundle(t, f.root, "v1.8.1-test", "")
		if output, err := f.installBundle(t, bundle, "", ""); err != nil {
			t.Fatalf("install failed: %v\n%s", err, output)
		}
		assertInstalledVersion(t, f, "v1.8.1-test")

		configFile := filepath.Join(f.config, "ipgw-meta", "config.yaml")
		if err := os.WriteFile(configFile, []byte("profiles: {}\n"), 0o600); err != nil {
			t.Fatalf("write user config: %v", err)
		}
		unrelated := filepath.Join(f.bin, "keep-me")
		if err := os.WriteFile(unrelated, []byte("keep\n"), 0o755); err != nil {
			t.Fatalf("write unrelated bin entry: %v", err)
		}

		output, err := f.run(t, []string{"--uninstall", "--install-root", f.install, "--bin-dir", f.bin}, nil)
		if err != nil {
			t.Fatalf("uninstall failed: %v\n%s", err, output)
		}
		if !strings.Contains(output, "uninstalled") || !strings.Contains(output, "preserved") {
			t.Fatalf("unexpected uninstall output:\n%s", output)
		}
		if _, err := os.Lstat(f.install); !os.IsNotExist(err) {
			t.Fatalf("install root still exists after uninstall: %v", err)
		}
		for _, name := range []string{"ipgw", "ipgw-meta", "ipgw-legacy"} {
			if _, err := os.Lstat(filepath.Join(f.bin, name)); !os.IsNotExist(err) {
				t.Fatalf("managed entry %s still exists after uninstall: %v", name, err)
			}
		}
		if string(mustReadFile(t, unrelated)) != "keep\n" {
			t.Fatal("unrelated binary in bin_dir was modified or removed")
		}
		if string(mustReadFile(t, configFile)) != "profiles: {}\n" {
			t.Fatal("user config.yaml was modified or removed")
		}
		if _, err := os.Stat(filepath.Join(f.config, "ipgw-meta", "launcher.yaml")); err != nil {
			t.Fatalf("launcher.yaml was unexpectedly removed: %v", err)
		}

		// Idempotent second uninstall
		output, err = f.run(t, []string{"--uninstall", "--install-root", f.install, "--bin-dir", f.bin}, nil)
		if err != nil {
			t.Fatalf("second uninstall failed: %v\n%s", err, output)
		}
		if !strings.Contains(output, "nothing to remove") {
			t.Fatalf("expected idempotent nothing-to-remove message, got:\n%s", output)
		}
	})

	t.Run("rejects incompatible flags and unmanaged install root", func(t *testing.T) {
		f := newUnixFixture(t)
		if output, err := f.run(t, []string{"--uninstall", "--version", "v1.8.1", "--install-root", f.install, "--bin-dir", f.bin}, nil); err == nil {
			t.Fatalf("--uninstall with --version unexpectedly succeeded:\n%s", output)
		}

		if err := os.MkdirAll(f.install, 0o755); err != nil {
			t.Fatalf("create unmanaged install root: %v", err)
		}
		if err := os.WriteFile(filepath.Join(f.install, "foreign.txt"), []byte("foreign\n"), 0o644); err != nil {
			t.Fatalf("write foreign file: %v", err)
		}
		if output, err := f.run(t, []string{"--uninstall", "--install-root", f.install, "--bin-dir", f.bin}, nil); err == nil {
			t.Fatalf("unmanaged install root unexpectedly removed:\n%s", output)
		}
		if string(mustReadFile(t, filepath.Join(f.install, "foreign.txt"))) != "foreign\n" {
			t.Fatal("foreign file in unmanaged install root was removed")
		}
	})
}

func (f *unixFixture) installBundleWithOverrides(t *testing.T, bundle testBundle, overrides map[string]string) (string, error) {
	t.Helper()
	return f.run(t, []string{
		"--bundle", bundle.path,
		"--bundle-sha256", bundle.sha256,
		"--version", bundle.version,
		"--install-root", f.install,
		"--bin-dir", f.bin,
	}, overrides)
}

func assertInstalledVersion(t *testing.T, f *unixFixture, version string) {
	t.Helper()
	for _, name := range []string{"ipgw", "ipgw-meta", "ipgw-legacy"} {
		path := filepath.Join(f.bin, name)
		if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("entry %s is not a published symbolic link: info=%v err=%v", name, info, err)
		}
		cmd := exec.Command(path, "--version")
		cmd.Dir = f.root
		cmd.Env = f.environment(nil)
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("run %s --version: %v\n%s", name, err, output)
		}
		expected := "IPGW-Meta " + version
		if strings.TrimSpace(string(output)) != expected {
			t.Fatalf("entry %s reports %q, want %q", name, strings.TrimSpace(string(output)), expected)
		}
	}
}

func assertInstalledModes(t *testing.T, f *unixFixture) {
	t.Helper()
	assertMode(t, f.install, 0o755)
	assertMode(t, filepath.Join(f.install, "versions"), 0o755)
	assertMode(t, f.bin, 0o755)
	assertMode(t, filepath.Join(f.config, "ipgw-meta"), 0o755)
	active := mustReadlink(t, filepath.Join(f.install, "active"))
	versionDir := filepath.Join(f.install, filepath.FromSlash(active))
	assertMode(t, versionDir, 0o755)
	for _, name := range []string{"ipgw", "ipgw-meta", "ipgw-legacy"} {
		assertMode(t, filepath.Join(versionDir, name), 0o755)
	}
	for _, name := range []string{"LICENSE", "launcher-default.yaml", "bundle-manifest.json", "SHA256SUMS"} {
		assertMode(t, filepath.Join(versionDir, name), 0o644)
	}
	assertMode(t, filepath.Join(f.config, "ipgw-meta", "launcher.yaml"), 0o600)
}

func assertMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Fatalf("mode for %s is %04o, want %04o", path, got, want)
	}
}

func assertTargetsAbsent(t *testing.T, f *unixFixture) {
	t.Helper()
	for _, path := range []string{f.install, f.bin, f.config} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("rejected invocation left target %s: %v", path, err)
		}
	}
}

func assertNoTransactionArtifacts(t *testing.T, f *unixFixture) {
	t.Helper()
	patterns := []string{
		filepath.Join(f.install, ".ipgw-meta-lock"),
		filepath.Join(f.install, ".transaction.*"),
		filepath.Join(f.install, ".staging.*"),
		filepath.Join(f.install, ".active-next.*"),
		filepath.Join(f.bin, ".ipgw-meta-lock"),
		filepath.Join(f.bin, ".ipgw-meta-backup.*"),
		filepath.Join(f.bin, ".*.next.*"),
		filepath.Join(f.config, "ipgw-meta", ".launcher.*"),
		filepath.Join(f.root, ".installer-tmp"),
	}
	for _, pattern := range patterns {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatalf("glob transaction artifacts: %v", err)
		}
		if len(matches) != 0 {
			t.Fatalf("unexpected transaction artifacts for %s: %v", pattern, matches)
		}
	}
}

func assertRecoveryArtifacts(t *testing.T, f *unixFixture) {
	t.Helper()
	transactions, err := filepath.Glob(filepath.Join(f.install, ".transaction.*"))
	if err != nil || len(transactions) != 1 {
		t.Fatalf("recovery transaction count=%d err=%v", len(transactions), err)
	}
	assertMode(t, transactions[0], 0o700)
	journal := filepath.Join(transactions[0], "journal")
	assertMode(t, journal, 0o600)
	journalText := string(mustReadFile(t, journal))
	if !strings.HasPrefix(journalText, "schema_version=1\nphase=ready-to-commit\n") {
		t.Fatalf("unexpected restricted journal:\n%s", journalText)
	}
	if strings.Contains(journalText, f.root) || strings.Contains(journalText, testToken) {
		t.Fatal("journal contains a test path or token instead of restricted state")
	}
	backups, err := filepath.Glob(filepath.Join(f.bin, ".ipgw-meta-backup.*"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("recovery backup count=%d err=%v", len(backups), err)
	}
	assertMode(t, backups[0], 0o700)
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	value, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return value
}

func mustReadlink(t *testing.T, path string) string {
	t.Helper()
	value, err := os.Readlink(path)
	if err != nil {
		t.Fatalf("read link %s: %v", path, err)
	}
	return value
}
