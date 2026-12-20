//go:build windows

package installtest

import (
	"archive/zip"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

const windowsTestToken = "ipgw-meta-install-test"

type windowsTestBundle struct {
	path    string
	sha256  string
	version string
}

type windowsFixture struct {
	root         string
	script       string
	home         string
	appData      string
	localAppData string
	install      string
	bin          string
	tempDir      string
	tokenFile    string
}

func newWindowsFixture(t *testing.T) *windowsFixture {
	t.Helper()
	rawRoot := t.TempDir()
	root, err := filepath.EvalSymlinks(rawRoot)
	if err != nil {
		t.Fatalf("resolve private test root: %v", err)
	}
	setPrivateDirectoryACL(t, root)
	f := &windowsFixture{
		root:         root,
		script:       filepath.Join(findWindowsRepoRoot(t), "install.ps1"),
		home:         filepath.Join(root, "home"),
		appData:      filepath.Join(root, "appdata"),
		localAppData: filepath.Join(root, "localappdata"),
		install:      filepath.Join(root, "install"),
		bin:          filepath.Join(root, "bin"),
		tempDir:      filepath.Join(root, "tmp"),
		tokenFile:    filepath.Join(root, ".ipgw-install-test-token"),
	}
	for _, dir := range []string{f.home, f.appData, f.localAppData, f.tempDir} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatalf("create fixture directory %s: %v", dir, err)
		}
	}
	if err := os.WriteFile(f.tokenFile, []byte(windowsTestToken), 0o600); err != nil {
		t.Fatalf("write installer test token: %v", err)
	}
	return f
}

func findWindowsRepoRoot(t *testing.T) string {
	t.Helper()
	current, err := os.Getwd()
	if err != nil {
		t.Fatalf("resolve installer test working directory: %v", err)
	}
	for {
		if info, statErr := os.Stat(filepath.Join(current, "install.ps1")); statErr == nil && !info.IsDir() {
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

func (f *windowsFixture) environment(overrides map[string]string) []string {
	env := make([]string, 0, 25)
	// GitHub's Windows images prewarm this cache so each short-lived Windows
	// PowerShell process does not pay the module-analysis cold-start penalty.
	for _, name := range []string{
		"COMSPEC", "OS", "PATH", "PATHEXT", "PROCESSOR_ARCHITECTURE", "PSModuleAnalysisCachePath",
		"PROGRAMDATA", "PROGRAMFILES", "PROGRAMFILES(X86)", "PROGRAMW6432",
		"SYSTEMDRIVE", "SYSTEMROOT", "WINDIR",
	} {
		if value, ok := os.LookupEnv(name); ok && value != "" {
			env = append(env, name+"="+value)
		}
	}
	values := map[string]string{
		"APPDATA":                 f.appData,
		"HOME":                    f.home,
		"LOCALAPPDATA":            f.localAppData,
		"USERPROFILE":             f.home,
		"TEMP":                    f.tempDir,
		"TMP":                     f.tempDir,
		"IPGW_INSTALL_TEST_ROOT":  f.root,
		"IPGW_INSTALL_TEST_TOKEN": windowsTestToken,
		"HTTPS_PROXY":             "http://127.0.0.1:1",
		"HTTP_PROXY":              "http://127.0.0.1:1",
		"ALL_PROXY":               "http://127.0.0.1:1",
		"NO_PROXY":                "",
	}
	for name, value := range overrides {
		values[name] = value
	}
	for name, value := range values {
		env = append(env, name+"="+value)
	}
	return env
}

func (f *windowsFixture) run(t *testing.T, args []string, overrides map[string]string) (string, error) {
	t.Helper()
	powershell, err := exec.LookPath("powershell.exe")
	if err != nil {
		t.Fatalf("locate Windows PowerShell: %v", err)
	}
	commandArgs := []string{"-NoLogo", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", f.script}
	commandArgs = append(commandArgs, args...)
	cmd := exec.Command(powershell, commandArgs...)
	cmd.Dir = f.root
	cmd.Env = f.environment(overrides)
	output, runErr := cmd.CombinedOutput()
	return string(output), runErr
}

func (f *windowsFixture) installBundle(t *testing.T, bundle windowsTestBundle, failpoint, rollbackFailpoint string) (string, error) {
	t.Helper()
	overrides := map[string]string{}
	if failpoint != "" {
		overrides["IPGW_INSTALL_TEST_FAILPOINT"] = failpoint
	}
	if rollbackFailpoint != "" {
		overrides["IPGW_INSTALL_TEST_ROLLBACK_FAILPOINT"] = rollbackFailpoint
	}
	return f.installBundleWithOverrides(t, bundle, overrides)
}

func (f *windowsFixture) installBundleWithOverrides(t *testing.T, bundle windowsTestBundle, overrides map[string]string) (string, error) {
	t.Helper()
	return f.run(t, []string{
		"-BundlePath", bundle.path,
		"-BundleSha256", bundle.sha256,
		"-Version", bundle.version,
		"-InstallRoot", f.install,
		"-BinDir", f.bin,
	}, overrides)
}

var (
	helperBinaryMu    sync.Mutex
	helperBinaryBytes = map[string][]byte{}
)

func syntheticWindowsBinary(t *testing.T, version string) []byte {
	t.Helper()
	helperBinaryMu.Lock()
	defer helperBinaryMu.Unlock()
	if value, ok := helperBinaryBytes[version]; ok {
		return append([]byte(nil), value...)
	}
	dir, err := os.MkdirTemp("", "ipgw-installer-helper-")
	if err != nil {
		t.Fatalf("create helper build directory: %v", err)
	}
	defer os.RemoveAll(dir)
	source := []byte(`package main
import (
	"fmt"
	"os"
)
var version string
func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println("IPGW-Meta", version)
		return
	}
	fmt.Println("synthetic ipgw installer entry")
}
`)
	sourcePath := filepath.Join(dir, "main.go")
	binaryPath := filepath.Join(dir, "entry.exe")
	if err := os.WriteFile(sourcePath, source, 0o600); err != nil {
		t.Fatalf("write helper source: %v", err)
	}
	cmd := exec.Command("go", "build", "-trimpath", "-o", binaryPath, "-ldflags=-s -w -X=main.version="+version, sourcePath)
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build synthetic Windows entry: %v\n%s", err, output)
	}
	value, err := os.ReadFile(binaryPath)
	if err != nil {
		t.Fatalf("read synthetic Windows entry: %v", err)
	}
	helperBinaryBytes[version] = append([]byte(nil), value...)
	return append([]byte(nil), value...)
}

func buildWindowsBundle(t *testing.T, root, version, extraName, specialName string) windowsTestBundle {
	t.Helper()
	return buildWindowsBundleWithEntries(t, root, version, extraName, specialName, nil)
}

func buildWindowsBundleWithEntries(t *testing.T, root, version, extraName, specialName string, entryContents map[string][]byte) windowsTestBundle {
	t.Helper()
	target := runtime.GOOS + "-" + runtime.GOARCH
	entryNames := []string{"ipgw.exe", "ipgw-meta.exe", "ipgw-legacy.exe"}
	entryBinary := syntheticWindowsBinary(t, version)
	contents := map[string][]byte{
		"ipgw.exe":              entryBinary,
		"ipgw-meta.exe":         entryBinary,
		"ipgw-legacy.exe":       entryBinary,
		"LICENSE":               []byte("synthetic installer test license\n"),
		"launcher-default.yaml": []byte("schema_version: 1\nmode: meta\ncohort: new-install\n"),
	}
	for name, content := range entryContents {
		contents[name] = content
	}
	entryHash := map[string]string{}
	for _, name := range entryNames {
		entryHash[name] = hashWindowsBytes(contents[name])
	}
	contents["bundle-manifest.json"] = []byte(fmt.Sprintf(`{
  "schema_version": 1,
  "product": "ipgw-meta",
  "module": "github.com/UnbalancedCat/ipgw-meta",
  "version": "%s",
  "platform": "%s",
  "entries": [
    {"path": "ipgw.exe", "sha256": "%s", "size": %d},
    {"path": "ipgw-meta.exe", "sha256": "%s", "size": %d},
    {"path": "ipgw-legacy.exe", "sha256": "%s", "size": %d}
  ],
  "launcher_default": "meta",
  "layout": "versioned-bundle-v1",
  "self_update": false,
  "uninstall": {"remove_all_three_entries": true, "preserve_user_config": true}
}
`, version, target,
		entryHash["ipgw.exe"], len(contents["ipgw.exe"]),
		entryHash["ipgw-meta.exe"], len(contents["ipgw-meta.exe"]),
		entryHash["ipgw-legacy.exe"], len(contents["ipgw-legacy.exe"]),
	))
	checksumNames := []string{"ipgw.exe", "ipgw-meta.exe", "ipgw-legacy.exe", "LICENSE", "launcher-default.yaml", "bundle-manifest.json"}
	var checksums strings.Builder
	for _, name := range checksumNames {
		fmt.Fprintf(&checksums, "%s  %s\n", hashWindowsBytes(contents[name]), name)
	}
	contents["SHA256SUMS"] = []byte(checksums.String())

	archivePath := filepath.Join(root, strings.ReplaceAll(version, "/", "-")+"-bundle-"+fmt.Sprint(time.Now().UnixNano())+".zip")
	archive, err := os.OpenFile(archivePath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatalf("create synthetic Windows bundle: %v", err)
	}
	zipWriter := zip.NewWriter(archive)
	members := []string{"ipgw.exe", "ipgw-meta.exe", "ipgw-legacy.exe", "LICENSE", "launcher-default.yaml", "bundle-manifest.json", "SHA256SUMS"}
	if extraName != "" {
		contents[extraName] = []byte("unexpected\n")
		members = append(members, extraName)
	}
	for _, name := range members {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		header.Modified = time.Unix(0, 0).UTC()
		mode := os.FileMode(0o644)
		if strings.HasSuffix(name, ".exe") {
			mode = 0o755
		}
		if name == specialName {
			mode = os.ModeSymlink | 0o777
		}
		header.SetMode(mode)
		writer, createErr := zipWriter.CreateHeader(header)
		if createErr != nil {
			t.Fatalf("create synthetic member %s: %v", name, createErr)
		}
		if _, writeErr := writer.Write(contents[name]); writeErr != nil {
			t.Fatalf("write synthetic member %s: %v", name, writeErr)
		}
	}
	if err := zipWriter.Close(); err != nil {
		t.Fatalf("close synthetic zip: %v", err)
	}
	if err := archive.Close(); err != nil {
		t.Fatalf("close synthetic Windows bundle: %v", err)
	}
	archiveBytes, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatalf("read synthetic Windows bundle: %v", err)
	}
	return windowsTestBundle{path: archivePath, sha256: hashWindowsBytes(archiveBytes), version: version}
}

func hashWindowsBytes(value []byte) string {
	sum := sha256.Sum256(value)
	return fmt.Sprintf("%x", sum[:])
}

func readWindowsBundleEntry(t *testing.T, bundle, name string) []byte {
	t.Helper()
	archive, err := zip.OpenReader(bundle)
	if err != nil {
		t.Fatalf("open Windows bundle: %v", err)
	}
	defer archive.Close()
	for _, entry := range archive.File {
		if entry.Name != name {
			continue
		}
		reader, err := entry.Open()
		if err != nil {
			t.Fatalf("open Windows bundle entry %s: %v", name, err)
		}
		defer reader.Close()
		content, err := io.ReadAll(reader)
		if err != nil {
			t.Fatalf("read Windows bundle entry %s: %v", name, err)
		}
		return content
	}
	t.Fatalf("Windows bundle does not contain %s", name)
	return nil
}

func windowsUpgradeBundle(t *testing.T, f *windowsFixture, fallbackVersion string) windowsTestBundle {
	t.Helper()
	if !nativeInstallArtifactConfigured() {
		return buildWindowsBundle(t, f.root, fallbackVersion, "", "")
	}
	asset := prepareNativeInstallAsset(t, f.root)
	f.script = asset.installerPath
	return windowsTestBundle{path: asset.bundlePath, sha256: asset.bundleSHA256, version: asset.version}
}

func windowsRejectionBundle(t *testing.T, f *windowsFixture, extraName, linkName string) windowsTestBundle {
	t.Helper()
	version := "v1.0.0"
	if nativeInstallArtifactConfigured() {
		asset := prepareNativeInstallAsset(t, f.root)
		f.script = asset.installerPath
		version = asset.version
	}
	return buildWindowsBundle(t, f.root, version, extraName, linkName)
}

func windowsPinnedInstallerVersion(t *testing.T, f *windowsFixture) string {
	t.Helper()
	if !nativeInstallArtifactConfigured() {
		return "v1.0.0"
	}
	asset := prepareNativeInstallAsset(t, f.root)
	f.script = asset.installerPath
	return asset.version
}

func writeWindowsLegacyLauncherSentinel(t *testing.T, f *windowsFixture) []byte {
	t.Helper()
	path := filepath.Join(f.appData, "ipgw-meta", "launcher.yaml")
	content := []byte("schema_version: 1\nmode: legacy\ncohort: native-preserve-test\n")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("write non-default launcher sentinel: %v", err)
	}
	assertPrivateWindowsACL(t, path, false)
	return mustReadWindowsFile(t, path)
}

func windowsVersionEntries(t *testing.T, f *windowsFixture) []string {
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

func assertWindowsVersionEntries(t *testing.T, f *windowsFixture, want []string) {
	t.Helper()
	got := windowsVersionEntries(t, f)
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
		f := newWindowsFixture(t)
		asset := prepareNativeInstallAsset(t, f.root)
		t.Log(nativeAssetDescription(asset))
		f.script = asset.installerPath
		candidate := windowsTestBundle{path: asset.bundlePath, sha256: asset.bundleSHA256, version: asset.version}
		if output, err := f.installBundle(t, candidate, "", ""); err != nil {
			t.Fatalf("fresh native release-asset install failed: %v\n%s", err, output)
		}
		assertWindowsInstalledVersion(t, f, candidate.version)
		assertWindowsActiveVersion(t, f, candidate.version)
		assertWindowsPrivateLayout(t, f)
		launcher := mustReadWindowsFile(t, filepath.Join(f.appData, "ipgw-meta", "launcher.yaml"))
		assertFreshLauncherState(t, launcher)
		pathState := strings.TrimSpace(string(mustReadWindowsFile(t, filepath.Join(f.root, ".ipgw-user-path"))))
		if !strings.EqualFold(pathState, f.bin) {
			t.Fatalf("native release-asset test PATH state is %q, want %q", pathState, f.bin)
		}
		assertNoWindowsTransactionArtifacts(t, f)
	})

	t.Run("packaged installer uninstalls its private CLI", func(t *testing.T) {
		f := newWindowsFixture(t)
		asset := prepareNativeInstallAsset(t, f.root)
		f.script = asset.installerPath
		bundle := windowsTestBundle{path: asset.bundlePath, sha256: asset.bundleSHA256, version: asset.version}
		if output, err := f.installBundle(t, bundle, "", ""); err != nil {
			t.Fatalf("install packaged CLI: %v\n%s", err, output)
		}
		launcherPath := filepath.Join(f.appData, "ipgw-meta", "launcher.yaml")
		launcher := mustReadWindowsFile(t, launcherPath)
		if output, err := f.run(t, []string{"-Uninstall", "-InstallRoot", f.install, "-BinDir", f.bin}, nil); err != nil {
			t.Fatalf("uninstall packaged CLI: %v\n%s", err, output)
		}
		for _, path := range []string{f.install, f.bin} {
			if _, err := os.Lstat(path); !os.IsNotExist(err) {
				t.Fatalf("packaged uninstall left %s: %v", path, err)
			}
		}
		if path := mustReadWindowsFile(t, filepath.Join(f.root, ".ipgw-user-path")); len(path) != 0 {
			t.Fatalf("packaged uninstall left CLI on user PATH: %q", path)
		}
		if string(mustReadWindowsFile(t, launcherPath)) != string(launcher) {
			t.Fatal("packaged uninstall changed launcher configuration")
		}
	})

	t.Run("upgrade preserves launcher", func(t *testing.T) {
		f := newWindowsFixture(t)
		baseline := buildWindowsBundle(t, f.root, "native-baseline", "", "")
		if output, err := f.installBundle(t, baseline, "", ""); err != nil {
			t.Fatalf("prepare native upgrade baseline: %v\n%s", err, output)
		}
		oldActive := resolvedWindowsActive(t, f)
		launcherPath := filepath.Join(f.appData, "ipgw-meta", "launcher.yaml")
		launcherBefore := writeWindowsLegacyLauncherSentinel(t, f)
		candidate := windowsUpgradeBundle(t, f, "unused")
		if candidate.version == baseline.version {
			t.Fatal("native candidate version must differ from the upgrade baseline")
		}
		if output, err := f.installBundle(t, candidate, "", ""); err != nil {
			t.Fatalf("native release-asset upgrade failed: %v\n%s", err, output)
		}
		assertWindowsInstalledVersion(t, f, candidate.version)
		assertWindowsActiveVersion(t, f, candidate.version)
		if active := resolvedWindowsActive(t, f); strings.EqualFold(active, oldActive) {
			t.Fatal("native release-asset upgrade did not switch active atomically")
		}
		launcherAfter := mustReadWindowsFile(t, launcherPath)
		if string(launcherAfter) != string(launcherBefore) {
			t.Fatal("native release-asset upgrade changed launcher selection")
		}
		assertNoWindowsTransactionArtifacts(t, f)
	})

	t.Run("basic rollback restores baseline", func(t *testing.T) {
		f := newWindowsFixture(t)
		baseline := buildWindowsBundle(t, f.root, "native-baseline", "", "")
		if output, err := f.installBundle(t, baseline, "", ""); err != nil {
			t.Fatalf("prepare native rollback baseline: %v\n%s", err, output)
		}
		oldActive := resolvedWindowsActive(t, f)
		oldLauncher := writeWindowsLegacyLauncherSentinel(t, f)
		oldVersions := windowsVersionEntries(t, f)
		candidate := windowsUpgradeBundle(t, f, "unused")
		output, err := f.installBundle(t, candidate, "before_commit", "")
		if err == nil {
			t.Fatalf("native release-asset rollback probe unexpectedly committed:\n%s", output)
		}
		if !strings.Contains(output, "installer test failpoint triggered: before_commit") {
			t.Fatalf("native rollback did not reach before_commit failpoint:\n%s", output)
		}
		assertWindowsInstalledVersion(t, f, baseline.version)
		assertWindowsActiveVersion(t, f, baseline.version)
		if active := resolvedWindowsActive(t, f); !strings.EqualFold(active, oldActive) {
			t.Fatal("native release-asset rollback did not restore active")
		}
		if launcher := mustReadWindowsFile(t, filepath.Join(f.appData, "ipgw-meta", "launcher.yaml")); string(launcher) != string(oldLauncher) {
			t.Fatal("native release-asset rollback changed launcher selection")
		}
		assertWindowsVersionEntries(t, f, oldVersions)
		assertNoWindowsTransactionArtifacts(t, f)
	})
}

func TestNativeManagedPathUpdate(t *testing.T) {
	f := newWindowsFixture(t)
	baseline := buildWindowsBundleWithEntries(t, f.root, testUpdateCurrent, "", "", map[string][]byte{
		"ipgw.exe":      nativeManagedLauncher(t, f.root, f.script, "ipgw.exe", readWindowsBundleEntry),
		"ipgw-meta.exe": nativeUpdaterHelper(t),
	})
	if output, err := f.installBundle(t, baseline, "", ""); err != nil {
		t.Fatalf("install running updater fixture: %v\n%s", err, output)
	}
	oldActive := resolvedWindowsActive(t, f)
	candidate := buildWindowsBundle(t, f.root, testUpdateTarget, "", "")
	environment := nativeUpdateServer(t, f.root, f.script, candidate.path, candidate.sha256)
	environment["PATH"] = f.bin + string(os.PathListSeparator) + os.Getenv("PATH")
	runNativeManagedUpdate(t, f.root, f.environment(environment))
	if got := resolvedWindowsActive(t, f); strings.EqualFold(got, oldActive) {
		t.Fatalf("self-update left active pointing to %q", got)
	}
	assertWindowsInstalledVersion(t, f, candidate.version)
	assertWindowsActiveVersion(t, f, candidate.version)
	assertWindowsHardLinks(t, f)
	if output, err := f.installBundle(t, candidate, "", ""); err != nil {
		t.Fatalf("reinstall after the PATH update did not recover transaction state: %v\n%s", err, output)
	}
	assertNoWindowsTransactionArtifacts(t, f)
}

func TestWindowsLauncherPathOrder(t *testing.T) {
	for _, oldFirst := range []bool{true, false} {
		t.Run(fmt.Sprintf("oldFirst=%v", oldFirst), func(t *testing.T) {
			f := newWindowsFixture(t)
			oldDir := filepath.Join(f.home, ".ipgw", "bin")
			if err := os.MkdirAll(oldDir, 0o700); err != nil {
				t.Fatal(err)
			}
			old := filepath.Join(oldDir, "ipgw.exe")
			if err := os.WriteFile(old, []byte("old launcher"), 0o600); err != nil {
				t.Fatal(err)
			}
			pathFile := filepath.Join(f.root, ".ipgw-user-path")
			path := oldDir
			if !oldFirst {
				path = f.bin + ";" + oldDir
			}
			if err := os.WriteFile(pathFile, []byte(path), 0o600); err != nil {
				t.Fatal(err)
			}
			bundle := buildWindowsBundle(t, f.root, "v1.0.0", "", "")
			output, err := f.installBundle(t, bundle, "", "")
			// Windows PowerShell wraps warnings at the console width.
			output = strings.Join(strings.Fields(output), " ")
			if err != nil || strings.Contains(output, "PATH shadowing") != oldFirst {
				t.Fatalf("unexpected PATH result: %v\n%s", err, output)
			}
			if oldFirst {
				path += ";" + f.bin
				for _, want := range []string{old, filepath.Join(f.bin, "ipgw.exe"), "Get-Command ipgw -All"} {
					if !strings.Contains(output, want) {
						t.Fatalf("missing %q in %q", want, output)
					}
				}
			}
			if string(mustReadWindowsFile(t, pathFile)) != path || string(mustReadWindowsFile(t, old)) != "old launcher" {
				t.Fatal("diagnostic changed PATH order or the previous launcher")
			}
			if !strings.Contains(string(mustReadWindowsFile(t, filepath.Join(f.appData, "ipgw-meta", "launcher.yaml"))), "mode: legacy") {
				t.Fatal("the previous installation should keep legacy mode")
			}
			assertWindowsInstalledVersion(t, f, bundle.version)
			assertNoWindowsTransactionArtifacts(t, f)
		})
	}
}

func TestWindowsOfflineFreshInstallAndUpgrade(t *testing.T) {
	f := newWindowsFixture(t)
	v1 := buildWindowsBundle(t, f.root, "v1.0.0", "", "")
	if output, err := f.installBundle(t, v1, "", ""); err != nil {
		t.Fatalf("fresh offline install failed: %v\n%s", err, output)
	}
	assertWindowsInstalledVersion(t, f, v1.version)
	assertWindowsActiveVersion(t, f, v1.version)
	assertWindowsPrivateLayout(t, f)
	launcherPath := filepath.Join(f.appData, "ipgw-meta", "launcher.yaml")
	launcherDefault := mustReadWindowsFile(t, launcherPath)
	assertFreshLauncherState(t, launcherDefault)
	launcherBefore := writeWindowsLegacyLauncherSentinel(t, f)
	pathState := strings.TrimSpace(string(mustReadWindowsFile(t, filepath.Join(f.root, ".ipgw-user-path"))))
	if !strings.EqualFold(pathState, f.bin) {
		t.Fatalf("test PATH state is %q, want %q", pathState, f.bin)
	}
	assertNoWindowsTransactionArtifacts(t, f)

	oldActive := resolvedWindowsActive(t, f)
	v2 := windowsUpgradeBundle(t, f, "v1.1.0")
	if output, err := f.installBundle(t, v2, "", ""); err != nil {
		t.Fatalf("offline upgrade failed: %v\n%s", err, output)
	}
	assertWindowsInstalledVersion(t, f, v2.version)
	assertWindowsActiveVersion(t, f, v2.version)
	if newActive := resolvedWindowsActive(t, f); strings.EqualFold(newActive, oldActive) {
		t.Fatal("upgrade did not atomically select a new version directory")
	}
	launcherAfter := mustReadWindowsFile(t, launcherPath)
	if string(launcherAfter) != string(launcherBefore) {
		t.Fatal("upgrade changed the existing launcher selection")
	}
	assertNoWindowsTransactionArtifacts(t, f)
}

func TestWindowsInstallerRepairsVerifiedEntryDrift(t *testing.T) {
	t.Run("rolls back the exact split state, then restores hardlinks", func(t *testing.T) {
		f := newWindowsFixture(t)
		baseline := buildWindowsBundle(t, f.root, "v1.7.0-test", "", "")
		if output, err := f.installBundle(t, baseline, "", ""); err != nil {
			t.Fatalf("install baseline: %v\n%s", err, output)
		}
		candidate := windowsUpgradeBundle(t, f, "v1.8.0-test")
		oldActive := resolvedWindowsActive(t, f)
		launcher := writeWindowsLegacyLauncherSentinel(t, f)
		newMeta := readWindowsBundleEntry(t, candidate.path, "ipgw-meta.exe")
		replaceWindowsEntry(t, f, "ipgw-meta.exe", newMeta)
		if err := os.Remove(filepath.Join(f.bin, "ipgw-legacy.exe")); err != nil {
			t.Fatalf("set missing legacy entry: %v", err)
		}

		output, err := f.installBundle(t, candidate, "after_entry_2", "")
		if err == nil || !strings.Contains(output, "after_entry_2") {
			t.Fatalf("expected a repair rollback after entry publication: %v\n%s", err, output)
		}
		if got := resolvedWindowsActive(t, f); !strings.EqualFold(got, oldActive) {
			t.Fatalf("rollback moved active to %q, want %q", got, oldActive)
		}
		if got := hashNativeFile(t, filepath.Join(f.bin, "ipgw-meta.exe")); got != hashWindowsBytes(newMeta) {
			t.Fatal("rollback changed the standalone entry from the split installation")
		}
		if _, err := os.Lstat(filepath.Join(f.bin, "ipgw-legacy.exe")); !os.IsNotExist(err) {
			t.Fatalf("rollback did not preserve absent legacy entry: %v", err)
		}
		if got, want := hashNativeFile(t, filepath.Join(f.bin, "ipgw.exe")), hashNativeFile(t, filepath.Join(oldActive, "ipgw.exe")); got != want {
			t.Fatal("rollback changed the original launcher")
		}
		assertNoWindowsTransactionArtifacts(t, f)
		if output, err := f.installBundle(t, candidate, "", ""); err != nil {
			t.Fatalf("repair known entry drift: %v\n%s", err, output)
		}
		assertWindowsInstalledVersion(t, f, candidate.version)
		assertWindowsActiveVersion(t, f, candidate.version)
		assertWindowsHardLinks(t, f)
		if string(mustReadWindowsFile(t, filepath.Join(f.appData, "ipgw-meta", "launcher.yaml"))) != string(launcher) {
			t.Fatal("repair changed the launcher selection")
		}
		assertNoWindowsTransactionArtifacts(t, f)
	})

	t.Run("unknown entry is preserved and repair is rejected", func(t *testing.T) {
		f := newWindowsFixture(t)
		baseline := buildWindowsBundle(t, f.root, "v1.7.0-test", "", "")
		if output, err := f.installBundle(t, baseline, "", ""); err != nil {
			t.Fatalf("install baseline: %v\n%s", err, output)
		}
		candidate := windowsUpgradeBundle(t, f, "v1.8.0-test")
		oldActive := resolvedWindowsActive(t, f)
		unknown := []byte("unrelated executable\n")
		replaceWindowsEntry(t, f, "ipgw-meta.exe", unknown)
		if output, err := f.installBundle(t, candidate, "", ""); err == nil || !strings.Contains(output, "Existing binary entries") {
			t.Fatalf("unknown entry should stop repair: %v\n%s", err, output)
		}
		if got := mustReadWindowsFile(t, filepath.Join(f.bin, "ipgw-meta.exe")); string(got) != string(unknown) {
			t.Fatal("repair touched the unknown entry")
		}
		if got := resolvedWindowsActive(t, f); !strings.EqualFold(got, oldActive) {
			t.Fatalf("rejected repair changed active to %q", got)
		}
		assertNoWindowsTransactionArtifacts(t, f)
	})

	t.Run("refuses locked or stale installations", func(t *testing.T) {
		f := newWindowsFixture(t)
		baseline := buildWindowsBundle(t, f.root, "v1.7.0-test", "", "")
		if output, err := f.installBundle(t, baseline, "", ""); err != nil {
			t.Fatalf("install baseline: %v\n%s", err, output)
		}
		lock := filepath.Join(f.bin, ".ipgw-meta-lock")
		if err := os.Mkdir(lock, 0o700); err != nil {
			t.Fatalf("hold installation lock: %v", err)
		}
		if output, err := f.installBundle(t, baseline, "", ""); err == nil || !strings.Contains(output, "stale installer lock") {
			t.Fatalf("installer did not reject a held lock: %v\n%s", err, output)
		}
		if output, err := f.run(t, []string{"-Uninstall", "-InstallRoot", f.install, "-BinDir", f.bin}, nil); err == nil || !strings.Contains(output, "stale installer lock") {
			t.Fatalf("uninstaller did not reject a held lock: %v\n%s", err, output)
		}
		if err := os.Remove(lock); err != nil {
			t.Fatalf("competing operation removed a lock it did not own: %v", err)
		}
		active := resolvedWindowsActive(t, f)
		previousGeneration := "0000000000000000-20000101000000-00000000"
		if output, err := f.installBundleWithOverrides(t, baseline, map[string]string{"IPGW_MANAGED_ACTIVE": previousGeneration}); err == nil ||
			!strings.Contains(output, "managed active version changed") {
			t.Fatalf("installer did not reject a stale generation: %v\n%s", err, output)
		}
		if got := resolvedWindowsActive(t, f); !strings.EqualFold(got, active) {
			t.Fatalf("stale update moved active to %q, want %q", got, active)
		}
		assertNoWindowsTransactionArtifacts(t, f)
		if output, err := f.installBundleWithOverrides(t, baseline, map[string]string{"IPGW_MANAGED_ACTIVE": filepath.Base(active)}); err != nil {
			t.Fatalf("retry from the current active generation: %v\n%s", err, output)
		}
		assertWindowsInstalledVersion(t, f, baseline.version)
		assertWindowsHardLinks(t, f)
		assertNoWindowsTransactionArtifacts(t, f)
	})
}

func replaceWindowsEntry(t *testing.T, f *windowsFixture, name string, value []byte) {
	t.Helper()
	entry := filepath.Join(f.bin, name)
	if err := os.Remove(entry); err != nil {
		t.Fatalf("detach managed entry %s: %v", name, err)
	}
	if err := os.WriteFile(entry, value, 0o600); err != nil {
		t.Fatalf("write standalone entry %s: %v", name, err)
	}
}

func assertWindowsHardLinks(t *testing.T, f *windowsFixture) {
	t.Helper()
	active := resolvedWindowsActive(t, f)
	for _, name := range []string{"ipgw.exe", "ipgw-meta.exe", "ipgw-legacy.exe"} {
		binInfo := assertPlainRegularFile(t, filepath.Join(f.bin, name), "published entry")
		activeInfo := assertPlainRegularFile(t, filepath.Join(active, name), "active entry")
		if !os.SameFile(binInfo, activeInfo) {
			t.Fatalf("published entry %s is not a hardlink to active", name)
		}
	}
}

func TestWindowsForwardFailpointsRestorePreviousInstall(t *testing.T) {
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
			f := newWindowsFixture(t)
			v1 := buildWindowsBundle(t, f.root, "v1.0.0", "", "")
			if output, err := f.installBundle(t, v1, "", ""); err != nil {
				t.Fatalf("prepare previous install: %v\n%s", err, output)
			}
			oldActive := resolvedWindowsActive(t, f)
			oldLauncher := writeWindowsLegacyLauncherSentinel(t, f)
			oldVersions := windowsVersionEntries(t, f)
			pathFile := filepath.Join(f.root, ".ipgw-user-path")
			oldPath := []byte(filepath.Join(f.root, "existing-bin"))
			if err := os.WriteFile(pathFile, oldPath, 0o600); err != nil {
				t.Fatalf("write previous test PATH state: %v", err)
			}
			v2 := windowsUpgradeBundle(t, f, "v1.1.0")
			output, err := f.installBundle(t, v2, point, "")
			if err == nil {
				t.Fatalf("failpoint %s unexpectedly committed:\n%s", point, output)
			}
			if !strings.Contains(output, "installer test failpoint triggered: "+point) {
				t.Fatalf("installer did not reach failpoint %s:\n%s", point, output)
			}
			if active := resolvedWindowsActive(t, f); !strings.EqualFold(active, oldActive) {
				t.Fatalf("failpoint %s did not restore the previous active junction", point)
			}
			if launcher := mustReadWindowsFile(t, filepath.Join(f.appData, "ipgw-meta", "launcher.yaml")); string(launcher) != string(oldLauncher) {
				t.Fatalf("failpoint %s changed the launcher selection", point)
			}
			assertWindowsInstalledVersion(t, f, v1.version)
			assertWindowsVersionEntries(t, f, oldVersions)
			if restoredPath := mustReadWindowsFile(t, pathFile); string(restoredPath) != string(oldPath) {
				t.Fatalf("failpoint %s did not restore test PATH state: got %q, want %q", point, restoredPath, oldPath)
			}
			assertNoWindowsTransactionArtifacts(t, f)
		})
	}
}

func TestWindowsRollbackFailpointsPreserveRecoveryMaterials(t *testing.T) {
	tests := []struct {
		point           string
		expectNewEntry  bool
		expectNewActive bool
	}{
		{point: "before_restore_entry_1", expectNewEntry: true, expectNewActive: true},
		{point: "before_restore_active", expectNewEntry: false, expectNewActive: true},
		{point: "before_remove_new_version", expectNewEntry: false, expectNewActive: false},
	}
	for _, test := range tests {
		t.Run(test.point, func(t *testing.T) {
			f := newWindowsFixture(t)
			v1 := buildWindowsBundle(t, f.root, "v1.0.0", "", "")
			if output, err := f.installBundle(t, v1, "", ""); err != nil {
				t.Fatalf("prepare previous install: %v\n%s", err, output)
			}
			v2 := windowsUpgradeBundle(t, f, "v1.1.0")
			output, err := f.installBundle(t, v2, "before_commit", test.point)
			if err == nil {
				t.Fatalf("rollback failpoint %s unexpectedly committed:\n%s", test.point, output)
			}
			if !strings.Contains(strings.ToLower(output), "recovery materials remain") {
				t.Fatalf("rollback failpoint did not report preserved recovery materials:\n%s", output)
			}
			if !strings.Contains(output, "installer test failpoint triggered: before_commit") ||
				!strings.Contains(output, "installer rollback failpoint triggered: "+test.point) {
				t.Fatalf("installer did not reach the requested forward and rollback failpoints:\n%s", output)
			}
			entryVersion := v1.version
			if test.expectNewEntry {
				entryVersion = v2.version
			}
			activeVersion := v1.version
			if test.expectNewActive {
				activeVersion = v2.version
			}
			assertWindowsInstalledVersion(t, f, entryVersion)
			assertWindowsActiveVersion(t, f, activeVersion)
			assertWindowsRecoveryArtifacts(t, f)
		})
	}
}

func TestWindowsOfflineInputPathArchiveAndACLRejections(t *testing.T) {
	t.Run("missing checksum has no target side effects", func(t *testing.T) {
		f := newWindowsFixture(t)
		bundle := windowsRejectionBundle(t, f, "", "")
		output, err := f.run(t, []string{
			"-BundlePath", bundle.path,
			"-Version", bundle.version,
			"-InstallRoot", f.install,
			"-BinDir", f.bin,
		}, nil)
		if err == nil {
			t.Fatalf("missing checksum unexpectedly succeeded:\n%s", output)
		}
		assertWindowsTargetsAbsent(t, f)
	})

	t.Run("wrong outer checksum", func(t *testing.T) {
		f := newWindowsFixture(t)
		bundle := windowsRejectionBundle(t, f, "", "")
		bundle.sha256 = strings.Repeat("0", 64)
		if output, err := f.installBundle(t, bundle, "", ""); err == nil {
			t.Fatalf("wrong outer checksum unexpectedly succeeded:\n%s", output)
		}
		assertWindowsTargetsAbsent(t, f)
	})

	for _, principal := range []struct {
		name string
		sid  string
	}{
		{name: "Users writable source", sid: "S-1-5-32-545"},
		{name: "Authenticated Users writable source", sid: "S-1-5-11"},
		{name: "Everyone writable source", sid: "S-1-1-0"},
	} {
		principal := principal
		t.Run(principal.name, func(t *testing.T) {
			f := newWindowsFixture(t)
			bundle := windowsRejectionBundle(t, f, "", "")
			grantPrincipalWrite(t, bundle.path, principal.sid)
			if output, err := f.installBundle(t, bundle, "", ""); err == nil {
				t.Fatalf("%s unexpectedly succeeded:\n%s", principal.name, output)
			}
			assertWindowsTargetsAbsent(t, f)
		})
	}

	t.Run("UNC source", func(t *testing.T) {
		f := newWindowsFixture(t)
		version := windowsPinnedInstallerVersion(t, f)
		output, err := f.run(t, []string{
			"-BundlePath", `\\localhost\C$\not-present.zip`,
			"-BundleSha256", strings.Repeat("0", 64),
			"-Version", version,
			"-InstallRoot", f.install,
			"-BinDir", f.bin,
		}, nil)
		if err == nil {
			t.Fatalf("UNC source unexpectedly succeeded:\n%s", output)
		}
		assertWindowsTargetsAbsent(t, f)
	})

	t.Run("junction source ancestor", func(t *testing.T) {
		f := newWindowsFixture(t)
		bundle := windowsRejectionBundle(t, f, "", "")
		realParent := filepath.Join(f.root, "source-real")
		if err := os.Mkdir(realParent, 0o700); err != nil {
			t.Fatalf("create real source directory: %v", err)
		}
		realBundle := filepath.Join(realParent, filepath.Base(bundle.path))
		if err := os.Rename(bundle.path, realBundle); err != nil {
			t.Fatalf("move source behind junction: %v", err)
		}
		linkParent := filepath.Join(f.root, "source-link")
		createJunction(t, linkParent, realParent)
		bundle.path = filepath.Join(linkParent, filepath.Base(realBundle))
		if output, err := f.installBundle(t, bundle, "", ""); err == nil {
			t.Fatalf("junction source ancestor unexpectedly succeeded:\n%s", output)
		}
		assertWindowsTargetsAbsent(t, f)
	})

	t.Run("overlapping targets", func(t *testing.T) {
		f := newWindowsFixture(t)
		bundle := windowsRejectionBundle(t, f, "", "")
		overlapBin := filepath.Join(f.install, "bin")
		output, err := f.run(t, []string{
			"-BundlePath", bundle.path,
			"-BundleSha256", bundle.sha256,
			"-Version", bundle.version,
			"-InstallRoot", f.install,
			"-BinDir", overlapBin,
		}, nil)
		if err == nil {
			t.Fatalf("overlapping targets unexpectedly succeeded:\n%s", output)
		}
		assertWindowsTargetsAbsent(t, f)
	})

	t.Run("junction target ancestor", func(t *testing.T) {
		f := newWindowsFixture(t)
		bundle := windowsRejectionBundle(t, f, "", "")
		realParent := filepath.Join(f.root, "redirect")
		if err := os.Mkdir(realParent, 0o700); err != nil {
			t.Fatalf("create redirect target: %v", err)
		}
		linkParent := filepath.Join(f.root, "linked-target")
		createJunction(t, linkParent, realParent)
		linkedInstall := filepath.Join(linkParent, "install")
		output, err := f.run(t, []string{
			"-BundlePath", bundle.path,
			"-BundleSha256", bundle.sha256,
			"-Version", bundle.version,
			"-InstallRoot", linkedInstall,
			"-BinDir", f.bin,
		}, nil)
		if err == nil {
			t.Fatalf("junction target ancestor unexpectedly succeeded:\n%s", output)
		}
		if _, err := os.Stat(filepath.Join(realParent, "install")); !os.IsNotExist(err) {
			t.Fatal("target ancestor rejection mutated the junction destination")
		}
	})

	t.Run("test token mismatch", func(t *testing.T) {
		f := newWindowsFixture(t)
		bundle := windowsRejectionBundle(t, f, "", "")
		output, err := f.installBundleWithOverrides(t, bundle, map[string]string{
			"IPGW_INSTALL_TEST_TOKEN": "wrong-token",
		})
		if err == nil {
			t.Fatalf("mismatched test token unexpectedly succeeded:\n%s", output)
		}
		assertWindowsTargetsAbsent(t, f)
	})

	t.Run("unexpected archive member", func(t *testing.T) {
		f := newWindowsFixture(t)
		bundle := windowsRejectionBundle(t, f, "unexpected-member", "")
		if output, err := f.installBundle(t, bundle, "", ""); err == nil {
			t.Fatalf("archive with an extra member unexpectedly succeeded:\n%s", output)
		}
		assertWindowsNoCommittedInstall(t, f)
	})

	t.Run("link-typed archive member", func(t *testing.T) {
		f := newWindowsFixture(t)
		bundle := windowsRejectionBundle(t, f, "", "LICENSE")
		if output, err := f.installBundle(t, bundle, "", ""); err == nil {
			t.Fatalf("archive with a link-typed member unexpectedly succeeded:\n%s", output)
		}
		assertWindowsNoCommittedInstall(t, f)
	})
}

func assertWindowsInstalledVersion(t *testing.T, f *windowsFixture, version string) {
	t.Helper()
	for _, name := range []string{"ipgw.exe", "ipgw-meta.exe", "ipgw-legacy.exe"} {
		path := filepath.Join(f.bin, name)
		info, err := os.Lstat(path)
		if err != nil {
			t.Fatalf("stat published entry %s: %v", name, err)
		}
		if info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			t.Fatalf("entry %s is not a regular published file: mode=%v", name, info.Mode())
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

func assertWindowsActiveVersion(t *testing.T, f *windowsFixture, version string) {
	t.Helper()
	path := filepath.Join(f.install, "active", "ipgw.exe")
	cmd := exec.Command(path, "--version")
	cmd.Dir = f.root
	cmd.Env = f.environment(nil)
	output, err := cmd.CombinedOutput()
	if err != nil {
		active := filepath.Join(f.install, "active")
		target, linkErr := os.Readlink(active)
		t.Logf("active junction target=%q readlink_error=%v", target, linkErr)
		for _, candidate := range []string{path, filepath.Join(target, "ipgw.exe")} {
			info, statErr := os.Stat(candidate)
			if statErr != nil {
				t.Logf("active diagnostic path=%q stat_error=%v", candidate, statErr)
			} else {
				t.Logf("active diagnostic path=%q size=%d mode=%v", candidate, info.Size(), info.Mode())
			}
		}
		if linkErr == nil {
			direct := exec.Command(filepath.Join(target, "ipgw.exe"), "--version")
			direct.Dir = f.root
			direct.Env = f.environment(nil)
			directOutput, directErr := direct.CombinedOutput()
			t.Logf("direct target execution error=%v output=%q", directErr, directOutput)
		}
		t.Fatalf("run active ipgw --version: %v\n%s", err, output)
	}
	expected := "IPGW-Meta " + version
	if strings.TrimSpace(string(output)) != expected {
		t.Fatalf("active entry reports %q, want %q", strings.TrimSpace(string(output)), expected)
	}
}

func resolvedWindowsActive(t *testing.T, f *windowsFixture) string {
	t.Helper()
	value, err := os.Readlink(filepath.Join(f.install, "active"))
	if err != nil {
		t.Fatalf("read active junction: %v", err)
	}
	if !filepath.IsAbs(value) {
		value = filepath.Join(f.install, value)
	}
	return filepath.Clean(value)
}

func assertWindowsPrivateLayout(t *testing.T, f *windowsFixture) {
	t.Helper()
	activeTarget := resolvedWindowsActive(t, f)
	for _, path := range []string{
		f.install,
		filepath.Join(f.install, "versions"),
		activeTarget,
		f.bin,
		filepath.Join(f.appData, "ipgw-meta"),
	} {
		assertPrivateWindowsACL(t, path, true)
	}
	for _, name := range []string{"ipgw.exe", "ipgw-meta.exe", "ipgw-legacy.exe", "LICENSE", "launcher-default.yaml", "bundle-manifest.json", "SHA256SUMS"} {
		assertPrivateWindowsACL(t, filepath.Join(activeTarget, name), false)
	}
	assertPrivateWindowsACL(t, filepath.Join(f.appData, "ipgw-meta", "launcher.yaml"), false)
}

func assertWindowsTargetsAbsent(t *testing.T, f *windowsFixture) {
	t.Helper()
	for _, path := range []string{f.install, f.bin, filepath.Join(f.appData, "ipgw-meta")} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("rejected invocation left target %s: %v", path, err)
		}
	}
}

func assertWindowsNoCommittedInstall(t *testing.T, f *windowsFixture) {
	t.Helper()
	if _, err := os.Lstat(filepath.Join(f.install, "active")); !os.IsNotExist(err) {
		t.Fatalf("rejected archive left an active installation: %v", err)
	}
	for _, name := range []string{"ipgw.exe", "ipgw-meta.exe", "ipgw-legacy.exe"} {
		if _, err := os.Lstat(filepath.Join(f.bin, name)); !os.IsNotExist(err) {
			t.Fatalf("rejected archive published %s: %v", name, err)
		}
	}
}

func assertNoWindowsTransactionArtifacts(t *testing.T, f *windowsFixture) {
	t.Helper()
	patterns := []string{
		filepath.Join(f.install, ".ipgw-meta-lock"),
		filepath.Join(f.install, ".transaction.*"),
		filepath.Join(f.install, ".staging.*"),
		filepath.Join(f.install, ".active-next.*"),
		filepath.Join(f.bin, ".ipgw-meta-lock"),
		filepath.Join(f.bin, ".ipgw-meta-backup.*"),
		filepath.Join(f.bin, ".*.next.*"),
		filepath.Join(f.appData, "ipgw-meta", ".launcher.*"),
		filepath.Join(f.root, ".installer-tmp"),
	}
	for _, pattern := range patterns {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatalf("glob Windows transaction artifacts: %v", err)
		}
		if len(matches) != 0 {
			t.Fatalf("unexpected Windows transaction artifacts for %s: %v", pattern, matches)
		}
	}
}

func assertWindowsRecoveryArtifacts(t *testing.T, f *windowsFixture) {
	t.Helper()
	transactions, err := filepath.Glob(filepath.Join(f.install, ".transaction.*"))
	if err != nil || len(transactions) != 1 {
		t.Fatalf("recovery transaction count=%d err=%v", len(transactions), err)
	}
	assertPrivateWindowsACL(t, transactions[0], true)
	journal := filepath.Join(transactions[0], "journal")
	assertPrivateWindowsACL(t, journal, false)
	journalText := string(mustReadWindowsFile(t, journal))
	if !strings.HasPrefix(journalText, "schema_version=1\nphase=ready-to-commit\n") {
		t.Fatalf("unexpected restricted journal:\n%s", journalText)
	}
	if strings.Contains(strings.ToLower(journalText), strings.ToLower(f.root)) || strings.Contains(journalText, windowsTestToken) {
		t.Fatal("journal contains a test path or token instead of restricted state")
	}
	backups, err := filepath.Glob(filepath.Join(f.bin, ".ipgw-meta-backup.*"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("recovery backup count=%d err=%v", len(backups), err)
	}
	assertPrivateWindowsACL(t, backups[0], true)
}

func setPrivateDirectoryACL(t *testing.T, path string) {
	t.Helper()
	script := `$p=$args[0]
$u=[Security.Principal.WindowsIdentity]::GetCurrent().User
$s=New-Object Security.Principal.SecurityIdentifier('S-1-5-18')
$a=New-Object Security.Principal.SecurityIdentifier('S-1-5-32-544')
$owner=[IO.Directory]::GetAccessControl($p,[Security.AccessControl.AccessControlSections]::Owner).GetOwner([Security.Principal.SecurityIdentifier])
# Elevated CI processes can create their own fresh fixture with Administrators
# as its default owner. Normalize only that case, before creating any contents.
if($owner.Value -cne $u.Value){
  $principal=New-Object Security.Principal.WindowsPrincipal([Security.Principal.WindowsIdentity]::GetCurrent())
  if($owner.Value -cne $a.Value -or !$principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)){throw 'unexpected new fixture owner'}
  if([IO.Directory]::GetFileSystemEntries($p).Length -ne 0){throw 'fixture owner normalization requires an empty directory'}
  $ownerACL=[IO.Directory]::GetAccessControl($p,[Security.AccessControl.AccessControlSections]::Owner)
  $ownerACL.SetOwner($u)
  [IO.Directory]::SetAccessControl($p,$ownerACL)
}
$acl=[IO.Directory]::GetAccessControl($p,[Security.AccessControl.AccessControlSections]::Access)
$acl.SetAccessRuleProtection($true,$false)
foreach($existing in @($acl.GetAccessRules($true,$false,[Security.Principal.SecurityIdentifier]))){[void]$acl.RemoveAccessRuleSpecific($existing)}
$inherit=[Security.AccessControl.InheritanceFlags]::ContainerInherit -bor [Security.AccessControl.InheritanceFlags]::ObjectInherit
foreach($sid in @($u,$s,$a)){
  $rule=New-Object Security.AccessControl.FileSystemAccessRule($sid,[Security.AccessControl.FileSystemRights]::FullControl,$inherit,[Security.AccessControl.PropagationFlags]::None,[Security.AccessControl.AccessControlType]::Allow)
  [void]$acl.AddAccessRule($rule)
}
[IO.Directory]::SetAccessControl($p,$acl)
$after=[IO.Directory]::GetAccessControl($p)
if($after.GetOwner([Security.Principal.SecurityIdentifier]).Value -cne $u.Value -or !$after.AreAccessRulesProtected){throw 'private fixture verification failed'}`
	runPowerShellHelper(t, script, path)
	assertPrivateWindowsACL(t, path, true)
}

func assertPrivateWindowsACL(t *testing.T, path string, requireProtected bool) {
	t.Helper()
	protected := "False"
	if requireProtected {
		protected = "True"
	}
	script := `$p=$args[0]
$requireProtected=[bool]::Parse($args[1])
$u=[Security.Principal.WindowsIdentity]::GetCurrent().User.Value
$allowed=@($u,'S-1-5-18','S-1-5-32-544')
$sections=[Security.AccessControl.AccessControlSections]::Access
$acl=if([IO.Directory]::Exists($p)){[IO.Directory]::GetAccessControl($p,$sections)}else{[IO.File]::GetAccessControl($p,$sections)}
if($requireProtected -and -not $acl.AreAccessRulesProtected){throw 'ACL inheritance is not protected'}
foreach($rule in $acl.GetAccessRules($true,$true,[Security.Principal.SecurityIdentifier])){
  if($rule.AccessControlType -eq [Security.AccessControl.AccessControlType]::Allow -and $allowed -cnotcontains $rule.IdentityReference.Value){throw ('unexpected allow ACE: '+$rule.IdentityReference.Value)}
}`
	runPowerShellHelper(t, script, path, protected)
}

func grantPrincipalWrite(t *testing.T, path, sidValue string) {
	t.Helper()
	script := `$p=$args[0]
$sidValue=$args[1]
$acl=[IO.File]::GetAccessControl($p,[Security.AccessControl.AccessControlSections]::Access)
$sid=New-Object Security.Principal.SecurityIdentifier($sidValue)
$rule=New-Object Security.AccessControl.FileSystemAccessRule($sid,[Security.AccessControl.FileSystemRights]::Write,[Security.AccessControl.AccessControlType]::Allow)
[void]$acl.AddAccessRule($rule)
[IO.File]::SetAccessControl($p,$acl)`
	runPowerShellHelper(t, script, path, sidValue)
}

func createJunction(t *testing.T, link, target string) {
	t.Helper()
	cmd := exec.Command("cmd.exe", "/d", "/c", "mklink", "/J", link, target)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("create test junction: %v\n%s", err, output)
	}
}

func runPowerShellHelper(t *testing.T, script string, args ...string) {
	t.Helper()
	powershell, err := exec.LookPath("powershell.exe")
	if err != nil {
		t.Fatalf("locate Windows PowerShell helper: %v", err)
	}
	var command strings.Builder
	command.WriteString("& { $ErrorActionPreference='Stop'; ")
	command.WriteString(script)
	command.WriteString(" }")
	for _, arg := range args {
		command.WriteString(" '")
		command.WriteString(strings.ReplaceAll(arg, "'", "''"))
		command.WriteString("'")
	}
	cmd := exec.Command(powershell, "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", command.String())
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("PowerShell helper failed: %v\n%s", err, output)
	}
}

func mustReadWindowsFile(t *testing.T, path string) []byte {
	t.Helper()
	value, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return value
}

func TestWindowsInstallerUninstall(t *testing.T) {
	t.Run("preserves shared GUI files, user PATH and config", func(t *testing.T) {
		f := newWindowsFixture(t)
		testPathFile := filepath.Join(f.root, ".ipgw-user-path")
		existingPath := `C:\Tools\ExistingBin`
		if err := os.WriteFile(testPathFile, []byte(existingPath), 0o600); err != nil {
			t.Fatalf("seed test user PATH: %v", err)
		}

		bundle := buildWindowsBundle(t, f.root, "v1.8.1-test", "", "")
		if output, err := f.installBundle(t, bundle, "", ""); err != nil {
			t.Fatalf("install failed: %v\n%s", err, output)
		}

		configFile := filepath.Join(f.appData, "ipgw-meta", "config.yaml")
		if err := os.WriteFile(configFile, []byte("profiles: {}\n"), 0o600); err != nil {
			t.Fatalf("write user config: %v", err)
		}
		unrelated := filepath.Join(f.bin, "keep-me.exe")
		if err := os.WriteFile(unrelated, []byte("keep\n"), 0o600); err != nil {
			t.Fatalf("write unrelated bin entry: %v", err)
		}
		gui := filepath.Join(f.install, "ipgw-gui.exe")
		if err := os.WriteFile(gui, []byte("gui\n"), 0o600); err != nil {
			t.Fatalf("write GUI sentry: %v", err)
		}

		output, err := f.run(t, []string{"-Uninstall", "-InstallRoot", f.install, "-BinDir", f.bin}, nil)
		if err != nil {
			t.Fatalf("uninstall failed: %v\n%s", err, output)
		}
		if !strings.Contains(output, "uninstalled") || !strings.Contains(output, "preserved") {
			t.Fatalf("unexpected uninstall output:\n%s", output)
		}
		for _, name := range []string{"active", "versions"} {
			if _, err := os.Lstat(filepath.Join(f.install, name)); !os.IsNotExist(err) {
				t.Fatalf("managed component %s still exists after uninstall: %v", name, err)
			}
		}
		if string(mustReadWindowsFile(t, gui)) != "gui\n" {
			t.Fatal("uninstall changed the GUI sentry in the shared root")
		}
		for _, name := range []string{"ipgw.exe", "ipgw-meta.exe", "ipgw-legacy.exe"} {
			if _, err := os.Lstat(filepath.Join(f.bin, name)); !os.IsNotExist(err) {
				t.Fatalf("managed entry %s still exists after uninstall: %v", name, err)
			}
		}
		if string(mustReadWindowsFile(t, unrelated)) != "keep\n" {
			t.Fatal("unrelated binary in bin dir was modified or removed")
		}
		if string(mustReadWindowsFile(t, configFile)) != "profiles: {}\n" {
			t.Fatal("user config.yaml was modified or removed")
		}
		wantPath := existingPath + ";" + f.bin
		if gotPath := strings.TrimSpace(string(mustReadWindowsFile(t, testPathFile))); gotPath != wantPath {
			t.Fatalf("user PATH after uninstall = %q, want %q", gotPath, wantPath)
		}

		// Idempotent second uninstall
		output, err = f.run(t, []string{"-Uninstall", "-InstallRoot", f.install, "-BinDir", f.bin}, nil)
		if err != nil {
			t.Fatalf("second uninstall failed: %v\n%s", err, output)
		}
		if !strings.Contains(output, "nothing to remove") {
			t.Fatalf("expected idempotent nothing-to-remove message, got:\n%s", output)
		}
	})

	t.Run("rejects incompatible flags and unmanaged install root", func(t *testing.T) {
		f := newWindowsFixture(t)
		if output, err := f.run(t, []string{"-Uninstall", "-Version", "v1.8.1", "-InstallRoot", f.install, "-BinDir", f.bin}, nil); err == nil {
			t.Fatalf("-Uninstall with -Version unexpectedly succeeded:\n%s", output)
		}

		if err := os.MkdirAll(f.install, 0o700); err != nil {
			t.Fatalf("create unmanaged install root: %v", err)
		}
		if err := os.WriteFile(filepath.Join(f.install, "foreign.txt"), []byte("foreign\n"), 0o600); err != nil {
			t.Fatalf("write foreign file: %v", err)
		}
		if output, err := f.run(t, []string{"-Uninstall", "-InstallRoot", f.install, "-BinDir", f.bin}, nil); err == nil {
			t.Fatalf("unmanaged install root unexpectedly removed:\n%s", output)
		}
		if string(mustReadWindowsFile(t, filepath.Join(f.install, "foreign.txt"))) != "foreign\n" {
			t.Fatal("foreign file in unmanaged install root was removed")
		}
	})
}
