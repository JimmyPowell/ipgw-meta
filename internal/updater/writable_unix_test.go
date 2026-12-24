//go:build !windows

package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// releaseServer publishes a synthetic v9.0.0 release and records downloads.
type releaseServer struct {
	*httptest.Server
	mu        sync.Mutex
	downloads []string
}

func newReleaseServer(t *testing.T, installer string) *releaseServer {
	t.Helper()
	archive := platformArchiveName(runtime.GOOS, runtime.GOARCH)
	bundle, bundleHash := buildSyntheticBundle(t, "v9.0.0", runtime.GOOS, runtime.GOARCH, false, "NEW")
	installerHash := sha256.Sum256([]byte(installer))
	files := map[string]string{
		"SHA256SUMS": fmt.Sprintf("%s  %s\n%s  install.sh\n", bundleHash, archive, hex.EncodeToString(installerHash[:])),
		archive:      string(bundle),
		"install.sh": installer,
	}
	s := &releaseServer{}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "latest" {
			release := githubRelease{TagName: "v9.0.0"}
			for asset := range files {
				release.Assets = append(release.Assets, githubAsset{Name: asset, BrowserDownloadURL: s.URL + "/" + asset})
			}
			_ = json.NewEncoder(w).Encode(release)
			return
		}
		s.mu.Lock()
		s.downloads = append(s.downloads, name)
		s.mu.Unlock()
		_, _ = w.Write([]byte(files[name]))
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *releaseServer) update(t *testing.T, ctx context.Context, executable string) error {
	t.Helper()
	client := New(Options{
		CurrentVersion: "v1.6.0", LatestReleaseURL: s.URL + "/latest", ExecutablePath: executable,
		HTTPClient: s.Client(), AllowCustomHosts: true,
	})
	check, err := client.Check(ctx)
	if err != nil || !check.UpdateAvailable {
		t.Fatalf("a check must not depend on directory permissions: %#v, %v", check, err)
	}
	_, err = client.Apply(ctx, check)
	return err
}

func denyWrites(t *testing.T, dir string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root bypasses directory permissions")
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
}

func TestUpdateChecksPermissionsBeforeDownload(t *testing.T) {
	server := newReleaseServer(t, "exit 99\n")
	var root, bin string // of the current managed layout
	managed := func(pick func(managedLayoutFixture) string) func(*testing.T) (string, string) {
		return func(t *testing.T) (string, string) {
			f := newManagedLayout(t, false)
			f.mark(t)
			root, bin = f.root, f.bin
			return filepath.Join(f.bin, "ipgw-meta"), pick(f)
		}
	}
	for _, tc := range []struct {
		name   string
		target UpdateTarget
		setup  func(*testing.T) (executable, denied string)
	}{
		{"install root", TargetInstallRoot, managed(func(f managedLayoutFixture) string { return f.root })},
		{"versions", TargetInstallRoot, managed(func(f managedLayoutFixture) string { return filepath.Join(f.root, "versions") })},
		{"command entries", TargetBinDir, managed(func(f managedLayoutFixture) string { return f.bin })},
		{"standalone", TargetProgramDir, func(t *testing.T) (string, string) {
			dir, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			exe := filepath.Join(dir, "ipgw")
			if err := os.WriteFile(exe, []byte("OLD"), 0o755); err != nil {
				t.Fatal(err)
			}
			return exe, dir
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, bin = "", ""
			exe, dir := tc.setup(t)
			before, err := os.ReadFile(exe)
			if err != nil {
				t.Fatal(err)
			}
			denyWrites(t, dir)
			server.downloads = nil
			var denied *NotWritableError
			err = server.update(t, t.Context(), exe)
			if !errors.As(err, &denied) {
				t.Fatalf("unexpected error: %v", err)
			}
			if denied.Target != tc.target || denied.Dir != dir || denied.InstallRoot != root || denied.BinDir != bin ||
				errors.Is(err, ErrStateUnconfirmed) {
				t.Fatalf("unexpected details: %#v", denied)
			}
			if strings.Contains(denied.Error(), dir) {
				t.Fatal("the error text must not contain local paths")
			}
			if len(server.downloads) != 0 {
				t.Fatalf("downloaded %q before reporting the permission problem", server.downloads)
			}
			if after, err := os.ReadFile(exe); err != nil || string(after) != string(before) {
				t.Fatal("the existing entry changed")
			}
		})
	}
}

func TestUpdateClassifiesInstallerFailures(t *testing.T) {
	for _, tc := range []struct {
		name, script string
		check        func(error) bool
	}{
		{"local failure", "echo 'secret /home/user' >&2; exit 1\n", func(err error) bool {
			return errors.Is(err, ErrInstallFailed) && errors.Is(err, ErrStateUnconfirmed)
		}},
		{"permissions changed after the check", `while (($#)); do [ "$1" = --bin-dir ] && chmod 555 "$2"; shift; done; exit 1` + "\n", func(err error) bool {
			var denied *NotWritableError
			return errors.As(err, &denied) && denied.Target == TargetBinDir && errors.Is(err, ErrStateUnconfirmed)
		}},
		{"success", "exit 0\n", func(err error) bool { return err == nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if os.Geteuid() == 0 {
				t.Skip("root bypasses directory permissions")
			}
			f := newManagedLayout(t, false)
			f.mark(t)
			t.Cleanup(func() { _ = os.Chmod(f.bin, 0o755) })
			err := newReleaseServer(t, tc.script).update(t, t.Context(), filepath.Join(f.bin, "ipgw-meta"))
			if !tc.check(err) {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestUpdateKeepsNetworkAndCancellationErrors(t *testing.T) {
	f := newManagedLayout(t, false)
	f.mark(t)
	exe := filepath.Join(f.bin, "ipgw-meta")
	server := newReleaseServer(t, "")
	client := New(Options{
		CurrentVersion: "v1.6.0", LatestReleaseURL: server.URL + "/latest", ExecutablePath: exe,
		HTTPClient: server.Client(), AllowCustomHosts: true,
	})
	check, err := client.Check(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	server.Close()
	var denied *NotWritableError
	if _, err = client.Apply(t.Context(), check); err == nil || errors.Is(err, ErrInstallFailed) || errors.As(err, &denied) {
		t.Fatalf("a refused connection must stay a network error: %v", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	started := filepath.Join(t.TempDir(), "started")
	go func() {
		for ctx.Err() == nil {
			if _, err := os.Stat(started); err == nil {
				cancel()
			}
		}
	}()
	defer cancel()
	err = newReleaseServer(t, "touch '"+started+"'; exec sleep 30\n").update(t, ctx, exe)
	if !errors.Is(err, context.Canceled) || errors.Is(err, ErrInstallFailed) || !errors.Is(err, ErrStateUnconfirmed) {
		t.Fatalf("a canceled installer must stay a cancellation: %v", err)
	}
}
