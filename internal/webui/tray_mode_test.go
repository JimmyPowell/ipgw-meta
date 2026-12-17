package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type testTrayModeController struct {
	store *StateStore
}

func (c testTrayModeController) Status() TrayModeStatus {
	mode := c.store.DesktopTrayMode()
	effective := mode
	if mode == TrayModeAuto {
		effective = TrayModePopover
	}
	return TrayModeStatus{Available: true, Mode: mode, Effective: effective}
}

func (c testTrayModeController) SetMode(mode TrayMode) (TrayModeStatus, error) {
	if err := c.store.SetDesktopTrayMode(mode); err != nil {
		return TrayModeStatus{}, err
	}
	return c.Status(), nil
}

func TestDesktopTrayModeAPIAndBackup(t *testing.T) {
	dir := privateTestDir(t)
	state := NewStateStore(dir)
	opts := Options{Gateway: &fakeGateway{}, Store: newFakeStore(), StateStore: state}
	server, err := NewServer(opts)
	if err != nil {
		t.Fatal(err)
	}
	const route = "/api/v1/desktop/tray-mode"
	call := func(srv *Server, method, path, body string, wantCode int) string {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != wantCode {
			t.Fatalf("%s %s returned %d, want %d: %s", method, path, rec.Code, wantCode, rec.Body.String())
		}
		return rec.Body.String()
	}
	readStatus := func(s string) TrayModeStatus {
		t.Helper()
		var result struct {
			Data TrayModeStatus `json:"data"`
		}
		if err := json.Unmarshal([]byte(s), &result); err != nil {
			t.Fatal(err)
		}
		return result.Data
	}
	if got := readStatus(call(server, http.MethodGet, route, "", http.StatusOK)); got != (TrayModeStatus{}) {
		t.Fatalf("unsupported desktop tray mode = %+v", got)
	}
	call(server, http.MethodPut, route, `{"mode":"main_window"}`, http.StatusBadRequest)

	opts.TrayMode = testTrayModeController{store: state}
	server, err = NewServer(opts)
	if err != nil {
		t.Fatal(err)
	}
	if got := readStatus(call(server, http.MethodGet, route, "", http.StatusOK)); got.Mode != TrayModeAuto || got.Effective != TrayModePopover || !got.Available {
		t.Fatalf("default tray mode = %+v", got)
	}
	call(server, http.MethodPut, route, `{"mode":"unknown"}`, http.StatusBadRequest)
	if got := readStatus(call(server, http.MethodPut, route, `{"mode":"main_window"}`, http.StatusOK)); got.Mode != TrayModeMainWindow || got.Effective != TrayModeMainWindow {
		t.Fatalf("updated tray mode = %+v", got)
	}
	if got := NewStateStore(dir).DesktopTrayMode(); got != TrayModeMainWindow {
		t.Fatalf("reloaded tray mode = %q", got)
	}

	backup := call(server, http.MethodGet, "/api/v1/system/backup", "", http.StatusOK)
	if strings.Contains(backup, "desktop_tray_mode") || strings.Contains(backup, "main_window") {
		t.Fatal("portable backup includes a machine-local tray setting")
	}
	call(server, http.MethodPost, "/api/v1/system/restore", `{"schema_version":1,"profiles":[],"preferences":{"window_mode":"full"}}`, http.StatusOK)
	if got := NewStateStore(dir).DesktopTrayMode(); got != TrayModeMainWindow {
		t.Fatalf("tray mode after restoring backup = %q", got)
	}
}

func TestDesktopTrayModeStateWriteFailure(t *testing.T) {
	blockedDir := filepath.Join(privateTestDir(t), "not-a-directory")
	if err := os.WriteFile(blockedDir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	state := NewStateStore(blockedDir)
	if err := state.SetDesktopTrayMode(TrayModeMainWindow); err == nil {
		t.Fatal("failed write unexpectedly succeeded")
	}
	if got := state.DesktopTrayMode(); got != TrayModeAuto {
		t.Fatalf("failed write changed tray mode to %q", got)
	}
}
