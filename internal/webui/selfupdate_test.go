package webui

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func TestSelfUpdaterRejectsDockerAndInvalidTag(t *testing.T) {
	u := NewSelfUpdater(NewEventBroker(10), nil, false, nil)
	if _, err := u.Start("v1.7.0"); err == nil {
		t.Fatal("expected error for non-ui-v tag")
	}

	t.Setenv("IPGW_RUNTIME", "docker")
	if _, err := u.Start("ui-v0.1.0-beta.3"); err == nil || !strings.Contains(err.Error(), "Docker") {
		t.Fatalf("expected Docker refusal error, got %v", err)
	}
}

func TestSelfUpdateZipExtractVerifyAndInPlaceReplace(t *testing.T) {
	dir := t.TempDir()
	targetExe := filepath.Join(dir, "ipgw-gui.exe")
	if err := os.WriteFile(targetExe, []byte("OLD_BINARY_CONTENT"), 0o755); err != nil {
		t.Fatalf("write old exe: %v", err)
	}

	// Create a valid zip archive containing new binary
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	w, err := zw.Create("ipgw-gui.exe")
	if err != nil {
		t.Fatalf("zip create: %v", err)
	}
	_, _ = w.Write([]byte("NEW_BINARY_V010_BETA3"))
	_ = zw.Close()

	sumBytes := sha256.Sum256(zipBuf.Bytes())
	goodHash := hex.EncodeToString(sumBytes[:])

	// Serve SHA256SUMS + zip over local httptest
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/SHA256SUMS"):
			_, _ = w.Write([]byte(goodHash + "  ipgw-gui-windows-amd64.zip\n"))
		case strings.HasSuffix(r.URL.Path, "/ipgw-gui-windows-amd64.zip"):
			_, _ = w.Write(zipBuf.Bytes())
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	u := NewSelfUpdater(NewEventBroker(10), nil, true, nil)
	u.downloadBaseURL = ts.URL

	// Verify checksum fetch + archive download + hash match + in-place replacement
	sums, err := u.fetchChecksums(t.Context(), ts.URL+"/ui-v0.1.0-beta.3/SHA256SUMS")
	if err != nil || sums["ipgw-gui-windows-amd64.zip"] != goodHash {
		t.Fatalf("fetchChecksums mismatch: sums=%v err=%v", sums, err)
	}

	zipPath := filepath.Join(dir, "download.zip")
	actualHash, err := u.downloadArchiveWithProgress(t.Context(), ts.URL+"/ui-v0.1.0-beta.3/ipgw-gui-windows-amd64.zip", zipPath, "ui-v0.1.0-beta.3")
	if err != nil || actualHash != goodHash {
		t.Fatalf("downloadArchiveWithProgress mismatch: got=%s want=%s err=%v", actualHash, goodHash, err)
	}

	if err := u.applyArchive(zipPath, "ipgw-gui.exe", targetExe, dir); err != nil {
		t.Fatalf("applyArchive: %v", err)
	}
	got, err := os.ReadFile(targetExe)
	if err != nil {
		t.Fatalf("read replaced exe: %v", err)
	}
	if string(got) != "NEW_BINARY_V010_BETA3" {
		t.Fatalf("unexpected replaced exe content: %q", string(got))
	}
}

func TestSelfUpdateMacBundleOrdinaryParent(t *testing.T) {
	dir := ordinaryInstallDir(t)
	const binary = "IPGW-Meta.app/Contents/MacOS/ipgw-gui"
	exe := filepath.Join(dir, binary)
	if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	if err := zw.AddFS(fstest.MapFS{binary: {Data: []byte("new"), Mode: 0o755}}); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	archive := filepath.Join(tmp, "update.zip")
	if err := os.WriteFile(archive, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := replaceMacAppBundle(archive, exe, tmp); err != nil {
		t.Fatal(err)
	}
	if contents, err := os.ReadFile(exe); err != nil || string(contents) != "new" {
		t.Fatal("bundle was not replaced", err)
	}
}
