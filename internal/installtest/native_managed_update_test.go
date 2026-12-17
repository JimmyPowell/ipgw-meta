//go:build linux || darwin || windows

package installtest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"debug/buildinfo"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"testing"
	"time"

	"github.com/UnbalancedCat/ipgw-meta/internal/cli"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
	"github.com/UnbalancedCat/ipgw-meta/internal/updater"
)

const (
	testUpdateRelease = "IPGW_INSTALLTEST_UPDATE_RELEASE"
	testUpdateCA      = "IPGW_INSTALLTEST_UPDATE_CA"
	testUpdateCurrent = "v1.0.0"
	testUpdateTarget  = "v2.0.0"
)

// The managed fixture installs a copy of this test executable as its CLI.
// The packaged launcher starts it through PATH. The test executable injects
// a loopback release client into the real CLI command.
func TestMain(m *testing.M) {
	releaseURL := os.Getenv(testUpdateRelease)
	if releaseURL == "" {
		os.Exit(m.Run())
	}
	ca, err := os.ReadFile(os.Getenv(testUpdateCA))
	roots := x509.NewCertPool()
	if err != nil || !roots.AppendCertsFromPEM(ca) {
		fmt.Fprintln(os.Stderr, "failed to load the release fixture CA")
		os.Exit(1)
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}
	client := updater.New(updater.Options{
		CurrentVersion:   testUpdateCurrent,
		LatestReleaseURL: releaseURL,
		HTTPClient:       &http.Client{Transport: transport},
		AllowCustomHosts: true,
	})
	os.Exit(cli.Execute(context.Background(), cli.Options{
		Mode:       cli.ModeMeta,
		Args:       os.Args[1:],
		NewGateway: func(config.Paths) cli.Gateway { return nil },
		Updater:    client,
		Input:      os.Stdin,
		Out:        os.Stdout,
		Err:        os.Stderr,
		Version:    testUpdateCurrent,
	}))
}

func nativeUpdaterHelper(t *testing.T) []byte {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatalf("locate test executable: %v", err)
	}
	return readBoundedRegularFile(t, executable, 64<<20, "updater fixture executable")
}

func nativeManagedLauncher(t *testing.T, root, installer, name string, readEntry func(*testing.T, string, string) []byte) []byte {
	t.Helper()
	if nativeInstallArtifactConfigured() {
		asset := prepareNativeInstallAsset(t, root)
		return checkedLauncher(t, "artifact", readEntry(t, asset.bundlePath, name))
	}
	if nativeInstallArtifactRequired() {
		t.Fatal("native install artifact is required but not configured")
	}
	launcher := filepath.Join(root, "fixture-"+name)
	command := exec.Command("go", "build", "-trimpath", "-o", launcher, "./cmd/ipgw")
	command.Dir = filepath.Dir(installer)
	t.Logf("BL-049 stage=launcher_build source=checkout target=%s/%s go=%s", runtime.GOOS, runtime.GOARCH, runtime.Version())
	// Don't copy raw compiler diagnostics (including workstation paths) into
	// reports. A failed build must stop the test before the installer runs.
	if err := command.Run(); err != nil {
		if command.ProcessState == nil {
			t.Fatal("BL-049 stage=launcher_build could not start go build")
		}
		t.Fatalf("BL-049 stage=launcher_build exit=%d; check local build diagnostics and protection events", command.ProcessState.ExitCode())
	}
	t.Log("BL-049 stage=launcher_read source=checkout")
	return checkedLauncher(t, "checkout", readBoundedRegularFile(t, launcher, 64<<20, "fixture launcher"))
}

// Inspect the very bytes going into the baseline bundle, before any execution.
// This checks build identity, not trust. Never substitute a different launcher.
func checkedLauncher(t *testing.T, source string, data []byte) []byte {
	t.Helper()
	info, err := buildinfo.Read(bytes.NewReader(data))
	if err != nil {
		t.Fatal("BL-049 stage=launcher_verify missing Go build information")
	}
	if !matchesLauncher(info) {
		t.Fatal("BL-049 stage=launcher_verify unexpected command or target")
	}
	t.Logf("BL-049 stage=launcher_verify source=%s target=%s/%s sha256=%x", source, runtime.GOOS, runtime.GOARCH, sha256.Sum256(data))
	return data
}

func matchesLauncher(info *buildinfo.BuildInfo) bool {
	if info.Path != "github.com/UnbalancedCat/ipgw-meta/cmd/ipgw" {
		return false
	}
	var osName, arch string
	for _, setting := range info.Settings {
		switch setting.Key {
		case "GOOS":
			osName = setting.Value
		case "GOARCH":
			arch = setting.Value
		}
	}
	return osName == runtime.GOOS && arch == runtime.GOARCH
}

func TestManagedLauncherIdentity(t *testing.T) {
	const launcher = "github.com/UnbalancedCat/ipgw-meta/cmd/ipgw"
	for _, tc := range []struct {
		name, path, osName, arch string
		want                     bool
	}{
		{"native", launcher, runtime.GOOS, runtime.GOARCH, true},
		{"wrong_command", launcher + "-meta", runtime.GOOS, runtime.GOARCH, false},
		{"wrong_os", launcher, "other", runtime.GOARCH, false},
		{"wrong_arch", launcher, runtime.GOOS, "other", false},
		{"unknown_target", launcher, "", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			info := &buildinfo.BuildInfo{Path: tc.path, Settings: []debug.BuildSetting{
				{Key: "GOOS", Value: tc.osName}, {Key: "GOARCH", Value: tc.arch},
			}}
			if matchesLauncher(info) != tc.want {
				t.Fatal("unexpected launcher identity result")
			}
		})
	}
}

func nativeUpdateServer(t *testing.T, root, scriptPath, bundlePath, bundleHash string) map[string]string {
	t.Helper()
	assetName := "ipgw-meta-" + runtime.GOOS + "-" + runtime.GOARCH + ".tar.gz"
	scriptName := "install.sh"
	if runtime.GOOS == "windows" {
		assetName = "ipgw-meta-" + runtime.GOOS + "-" + runtime.GOARCH + ".zip"
		scriptName = "install.ps1"
	}
	script := readBoundedRegularFile(t, scriptPath, 1<<20, "update installer")
	bundle := readBoundedRegularFile(t, bundlePath, 128<<20, "update bundle")
	checksums := fmt.Sprintf("%s  %s\n%s  %s\n", bundleHash, assetName, hashNativeFile(t, scriptPath), scriptName)
	assets := map[string][]byte{
		assetName:    bundle,
		scriptName:   script,
		"SHA256SUMS": []byte(checksums),
	}
	type releaseAsset struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
		Size int    `json:"size"`
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/latest" {
			release := struct {
				Tag    string         `json:"tag_name"`
				Assets []releaseAsset `json:"assets"`
			}{Tag: testUpdateTarget}
			for _, name := range []string{assetName, scriptName, "SHA256SUMS"} {
				release.Assets = append(release.Assets, releaseAsset{Name: name, URL: "https://" + r.Host + "/" + name, Size: len(assets[name])})
			}
			_ = json.NewEncoder(w).Encode(release)
			return
		}
		if content, exists := assets[r.URL.Path[1:]]; exists {
			_, _ = w.Write(content)
		} else {
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	caPath := filepath.Join(root, "fixture-release-ca.pem")
	if err := os.WriteFile(caPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0o600); err != nil {
		t.Fatalf("write the test release CA: %v", err)
	}
	return map[string]string{testUpdateRelease: server.URL + "/latest", testUpdateCA: caPath}
}

func runNativeManagedUpdate(t *testing.T, root string, environment []string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, "sh", "-c", "exec ipgw --json update --yes")
	if runtime.GOOS == "windows" {
		command = exec.CommandContext(ctx, "cmd.exe", "/d", "/c", "ipgw --json update --yes")
	}
	command.Dir = root
	command.Env = environment
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("run packaged launcher update via PATH: %v\n%s", err, output)
	}
	var result struct {
		OK   bool                `json:"ok"`
		Data updater.ApplyResult `json:"data"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		t.Fatalf("decode PATH update output: %v\n%s", err, output)
	}
	if !result.OK || result.Data.Layout != "installer" || result.Data.Outcome != "updated" ||
		result.Data.TargetVersion != testUpdateTarget || result.Data.UpdatedEntries != 3 {
		t.Fatalf("unexpected PATH update result: %s", output)
	}
}
