package webui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

// t.TempDir may have inherited permissions on Windows. Use an explicit private root.
func privateTestDir(t testing.TB) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "cfg")
	if err := config.EnsurePrivateDirectory(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestColdConfigPaths(t *testing.T) {
	for _, first := range []string{"desktop", "web", "cli", "concurrent"} {
		t.Run(first, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "empty", "cfg")
			if checkConfigDirWritable(dir) || dataDirectoryState(dir) != "uninitialized" {
				t.Fatal("missing is not empty")
			}
			if _, e := os.Stat(dir); !os.IsNotExist(e) {
				t.Fatal("probe created directory")
			}
			runConfigInitializers(t, dir, first)
			checkInitializedConfig(t, dir, first)
		})
	}
}

// Exercise the desktop's first read-only requests and first profile write
// against a real store, with no gateway traffic or saved credential.
func TestColdConfigDesktopFirstProfile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cfg")
	store := &config.Store{Path: filepath.Join(dir, "config.yaml")}
	s, err := NewServer(Options{ConfigBaseDir: dir, Gateway: &fakeGateway{}, Store: store, Window: &testDesktopWindow{}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.closeHistory()
	info := trendRequest(s, "GET", "/api/v1/system/info", nil)
	var response struct{ Data systemInfoResponse }
	if err := json.Unmarshal(info.Body.Bytes(), &response); err != nil || info.Code != 200 ||
		response.Data.DataDirectoryState != "ready" || !response.Data.DataWritable {
		t.Fatalf("initial system info: status=%d directory=%q writable=%t err=%v", info.Code, response.Data.DataDirectoryState, response.Data.DataWritable, err)
	}
	if status := trendRequest(s, "GET", "/api/v1/status", nil); status.Code != 200 {
		t.Fatalf("initial gateway status: HTTP %d", status.Code)
	}
	save := trendRequest(s, "POST", "/api/v1/profiles", map[string]any{
		"name": "campus", "username": "sample", "provider": "prompt", "create_only": true,
	})
	if save.Code != 200 {
		t.Fatalf("first profile write: HTTP %d", save.Code)
	}
	cfg, found, err := store.Load()
	if err != nil || !found || cfg.Profiles["campus"].Credential.Provider != config.ProviderPrompt {
		t.Fatalf("first profile read: found=%v err=%v", found, err)
	}
}

func runConfigInitializers(t *testing.T, dir, first string) {
	t.Helper()
	var wg sync.WaitGroup
	start := make(chan struct{})
	for _, action := range []string{"desktop", "web", "cli"} {
		if first != "concurrent" && first != action {
			continue
		}
		wg.Go(func() {
			<-start
			if err := initializeConfig(dir, action); err != nil {
				t.Errorf("%s initialization: %v", action, err)
			}
		})
	}
	close(start)
	wg.Wait()
}

func initializeConfig(dir, action string) error {
	store := &config.Store{Path: filepath.Join(dir, "config.yaml")}
	switch action {
	case "desktop":
		s, err := NewServer(Options{ConfigBaseDir: dir, Gateway: &fakeGateway{}, Store: store, Window: &testDesktopWindow{}})
		if err == nil {
			s.closeHistory()
		}
		return err
	case "web":
		return SaveWebConfig(DefaultWebConfigPath(dir), DefaultWebConfig())
	case "cli":
		return store.Save(config.Default())
	default:
		return fmt.Errorf("unknown initializer %q", action)
	}
}

func checkInitializedConfig(t *testing.T, dir, first string) {
	t.Helper()
	if !checkConfigDirWritable(dir) {
		t.Fatal("expected initialized private directory")
	}
	store := &config.Store{Path: filepath.Join(dir, "config.yaml")}
	// Read the first writes before another Save could mask a failure.
	if first == "cli" || first == "concurrent" {
		if _, ok, err := store.Load(); err != nil || !ok {
			t.Fatalf("first CLI write: found=%v err=%v", ok, err)
		}
	}
	if first == "web" || first == "concurrent" {
		path := DefaultWebConfigPath(dir)
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadWebConfig(path, false); err != nil {
			t.Fatalf("first WebUI write: %v", err)
		}
	}
	if err := store.Save(config.Default()); err != nil {
		t.Fatalf("subsequent save: %v", err)
	}
	if _, ok, err := store.Load(); err != nil || !ok {
		t.Fatalf("read after save: found=%v err=%v", ok, err)
	}
}
