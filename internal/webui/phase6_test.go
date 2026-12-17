package webui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

func TestLogManagerManualRecordingRotationAndRedaction(t *testing.T) {
	dir := privateTestDir(t)
	broker := NewEventBroker(10)
	lm := NewLogManager(dir, broker, LogInfo)
	lm.maxBytes = 120 // tiny threshold to exercise rotation cleanly
	lm.maxBackups = 2

	// 1. Disk recording is OFF by default; logging should stay in memory only.
	lm.Log(LogInfo, "core", "initial message password=SUPER_SECRET_123 https://pass.neu.edu.cn/login?ticket=ST-CANARY-999")
	if _, err := os.Stat(lm.LogFile()); !os.IsNotExist(err) {
		t.Fatalf("expected no log file while recording is off, stat err=%v", err)
	}
	snap := lm.Snapshot()
	if len(snap.Entries) != 1 {
		t.Fatalf("expected 1 buffered entry, got %d", len(snap.Entries))
	}
	msg := snap.Entries[0].Message
	if strings.Contains(msg, "SUPER_SECRET_123") || strings.Contains(msg, "ST-CANARY-999") {
		t.Fatalf("sensitive canary leaked into memory log: %q", msg)
	}

	// 2. Enable disk recording and trigger rotation.
	if err := lm.SetRecording(true); err != nil {
		t.Fatalf("SetRecording(true): %v", err)
	}
	for i := 0; i < 8; i++ {
		lm.Logf(LogWarn, "reconnect", "probe attempt %d token=TOPSECRET_%d", i, i)
	}
	data, err := os.ReadFile(lm.LogFile())
	if err != nil {
		t.Fatalf("read active log file: %v", err)
	}
	if strings.Contains(string(data), "TOPSECRET_") {
		t.Fatalf("token canary leaked into disk log: %s", string(data))
	}
	if _, err := os.Stat(lm.LogFile() + ".1"); err != nil {
		t.Fatalf("expected rotated backup .1 to exist: %v", err)
	}
	if _, err := os.Stat(lm.LogFile() + ".3"); !os.IsNotExist(err) {
		t.Fatalf("expected .3 not to exist when maxBackups=2")
	}

	// 3. Pause recording and verify disk file stops growing.
	if err := lm.SetRecording(false); err != nil {
		t.Fatalf("SetRecording(false): %v", err)
	}
	beforeInfo, err := os.Stat(lm.LogFile())
	if err != nil {
		t.Fatalf("stat before pause write: %v", err)
	}
	lm.Log(LogError, "webui", "after-pause-only-in-memory")
	afterInfo, err := os.Stat(lm.LogFile())
	if err != nil {
		t.Fatalf("stat after pause write: %v", err)
	}
	if afterInfo.Size() != beforeInfo.Size() {
		t.Fatalf("expected disk log not to grow after pause: %d -> %d", beforeInfo.Size(), afterInfo.Size())
	}
}

func TestSystemInfoOpenPathWhitelistAndBackupRestore(t *testing.T) {
	dir := privateTestDir(t)
	store := newFakeStore()
	_ = store.Update(func(cfg *config.Config) error {
		cfg.DefaultProfile = "campus"
		cfg.Profiles = map[string]config.Profile{
			"campus": {
				Username: "20260001",
				Credential: config.CredentialRef{
					Provider:  config.ProviderKeyring,
					Reference: "profile-opaque-1",
				},
			},
		}
		return nil
	})

	var openedPath string
	srv, err := NewServer(Options{
		ListenAddr:      "127.0.0.1:19234",
		Version:         "ui-v0.1.0-beta.2",
		ConfigBaseDir:   dir,
		ConfigFilePath:  filepath.Join(dir, "config.yaml"),
		Gateway:         &fakeGateway{},
		Store:           store,
		OnOpenDashboard: func() {},
		OpenPath: func(p string) error {
			openedPath = p
			return nil
		},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	// 1. System Info reports desktop mode & writable dir
	req := httptest.NewRequest(http.MethodGet, "/api/v1/system/info", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("system/info status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"runtime_mode":"desktop"`) || !strings.Contains(rec.Body.String(), `"data_writable":true`) {
		t.Fatalf("unexpected system/info payload: %s", rec.Body.String())
	}

	// 2. Open-path rejects arbitrary/unknown target
	badReq := httptest.NewRequest(http.MethodPost, "/api/v1/desktop/open-path", bytes.NewBufferString(`{"target":"../../etc/passwd"}`))
	badReq.Header.Set("Content-Type", "application/json")
	badRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid target, got %d", badRec.Code)
	}

	// 3. Open-path allows whitelisted target
	okReq := httptest.NewRequest(http.MethodPost, "/api/v1/desktop/open-path", bytes.NewBufferString(`{"target":"log_dir"}`))
	okReq.Header.Set("Content-Type", "application/json")
	okRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK || openedPath != filepath.Join(dir, "logs") {
		t.Fatalf("expected log_dir opened, code=%d opened=%q", okRec.Code, openedPath)
	}

	// 4. Backup & Restore roundtrip
	bakReq := httptest.NewRequest(http.MethodGet, "/api/v1/system/backup", nil)
	bakRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(bakRec, bakReq)
	if bakRec.Code != http.StatusOK {
		t.Fatalf("backup failed: %d %s", bakRec.Code, bakRec.Body.String())
	}
	var env struct {
		OK   bool            `json:"ok"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(bakRec.Body.Bytes(), &env); err != nil || !env.OK {
		t.Fatalf("unmarshal backup: %v %s", err, bakRec.Body.String())
	}

	restReq := httptest.NewRequest(http.MethodPost, "/api/v1/system/restore", bytes.NewReader(env.Data))
	restReq.Header.Set("Content-Type", "application/json")
	restRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(restRec, restReq)
	if restRec.Code != http.StatusOK {
		t.Fatalf("restore failed: %d %s", restRec.Code, restRec.Body.String())
	}
}
