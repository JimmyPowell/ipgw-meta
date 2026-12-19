package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime/debug"
	"testing"
)

func TestNormalizeCoreVersion(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{in: "", want: DefaultCoreVersion},
		{in: "   ", want: DefaultCoreVersion},
		{in: "dev", want: DefaultCoreVersion},
		{in: " v1.7.1 ", want: "v1.7.1"},
		{in: "v1.8.0", want: "v1.8.0"},
	}
	for _, tt := range tests {
		if got := NormalizeCoreVersion(tt.in); got != tt.want {
			t.Errorf("NormalizeCoreVersion(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestNewServerCoreVersionNormalization(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty defaults to DefaultCoreVersion", in: "", want: DefaultCoreVersion},
		{name: "dev defaults to DefaultCoreVersion", in: "dev", want: DefaultCoreVersion},
		{name: "explicit injected version preserved", in: "v1.9.0", want: "v1.9.0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv, err := NewServer(Options{
				ListenAddr:    "127.0.0.1:0",
				ConfigBaseDir: t.TempDir(),
				Version:       "ui-v0.1.6-beta",
				CoreVersion:   tt.in,
				Gateway:       &fakeGateway{},
				Store:         newFakeStore(),
			})
			if err != nil {
				t.Fatalf("NewServer: %v", err)
			}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/status", nil)
			srv.Handler().ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET /api/v1/auth/status = %d, want 200", rec.Code)
			}
			var body struct {
				Data struct {
					CoreVersion string `json:"core_version"`
				} `json:"data"`
			}
			if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if body.Data.CoreVersion != tt.want {
				t.Errorf("core_version = %q, want %q", body.Data.CoreVersion, tt.want)
			}
		})
	}
}

func TestAuthStatusBuildMetadata(t *testing.T) {
	tests := []struct {
		name         string
		version      string
		revision     string
		sourceBuild  bool
		bundledIntro bool
	}{
		{name: "UI release", version: "ui-v0.1.15-beta", revision: "0123456789ab"},
		{name: "previous release", version: "ui-v0.2.1-beta"},
		{name: "bundled release", version: bundledUITag, bundledIntro: true},
		{name: "local dev build", version: "dev", sourceBuild: true, revision: "0123456789ab"},
		{name: "branch build without revision", version: "main", sourceBuild: true},
		{name: "unspecified build version", sourceBuild: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server, err := NewServer(Options{
				ConfigBaseDir: t.TempDir(),
				Version:       tt.version,
				Gateway:       &fakeGateway{},
				Store:         newFakeStore(),
			})
			if err != nil {
				t.Fatalf("NewServer: %v", err)
			}
			server.build.revision = tt.revision
			response := httptest.NewRecorder()
			server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/auth/status", nil))
			if response.Code != http.StatusOK {
				t.Fatalf("auth status returned %d: %s", response.Code, response.Body.String())
			}
			var envelope struct {
				Data map[string]any `json:"data"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
				t.Fatalf("decode auth status: %v", err)
			}
			if envelope.Data["dev_version"] != "0.1.23-beta" || envelope.Data["history_intro"] != tt.bundledIntro {
				t.Fatal("incorrect development version or history intro")
			}
			if envelope.Data["core_version"] != "v1.9.5" {
				t.Fatalf("unexpected installed core version: %v", envelope.Data["core_version"])
			}
			source, hasSource := envelope.Data["source_build"]
			if hasSource != tt.sourceBuild || (hasSource && source != true) {
				t.Fatalf("source_build = %v (present: %v), want present: %v", source, hasSource, tt.sourceBuild)
			}
			revision, hasRevision := envelope.Data["build_revision"]
			wantRevision := tt.sourceBuild && tt.revision != ""
			if hasRevision != wantRevision || (hasRevision && revision != tt.revision) {
				t.Fatalf("build_revision = %v (present: %v), want %q (present: %v)", revision, hasRevision, tt.revision, wantRevision)
			}
		})
	}
}

func TestShortGitRevision(t *testing.T) {
	tests := []struct {
		name string
		info *debug.BuildInfo
		want string
	}{
		{name: "no build info"},
		{name: "no VCS settings", info: &debug.BuildInfo{}},
		{name: "non-Git revision", info: buildInfoRevision("hg", "0123456789abcdef0123456789abcdef01234567")},
		{name: "malformed Git revision", info: buildInfoRevision("git", "0123456789abcdef0123456789abcdef0123456z")},
		{name: "too-short Git revision", info: buildInfoRevision("git", "0123456789ab")},
		{name: "SHA-1 Git revision", info: buildInfoRevision("git", "0123456789ABCDEF0123456789ABCDEF01234567"), want: "0123456789ab"},
		{name: "SHA-256 Git revision", info: buildInfoRevision("git", "0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF"), want: "0123456789ab"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := shortGitRevision(tt.info); got != tt.want {
				t.Fatalf("shortGitRevision = %q, want %q", got, tt.want)
			}
		})
	}
}

func buildInfoRevision(vcs, revision string) *debug.BuildInfo {
	return &debug.BuildInfo{Settings: []debug.BuildSetting{
		{Key: "vcs", Value: vcs},
		{Key: "vcs.revision", Value: revision},
	}}
}
