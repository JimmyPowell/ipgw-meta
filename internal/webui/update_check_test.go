package webui

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
)

type uiReleaseTestTransport func(*http.Request) (*http.Response, error)

func (roundTrip uiReleaseTestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return roundTrip(r)
}

func TestUpdateCheckOnlyChecksUIReleases(t *testing.T) {
	const currentUI = "ui-v0.1.15-beta"
	platform := runtime.GOOS + "-" + runtime.GOARCH
	tests := []struct {
		name       string
		status     int
		releases   string
		latestUI   string
		wantUpdate bool
		wantError  string
	}{
		{
			name:   "eligible UI release and unrelated CLI release",
			status: http.StatusOK,
			releases: `[
				{"tag_name":"v1.8.2","html_url":"https://github.com/example/cli"},
				{"tag_name":"ui-v0.1.99-beta","draft":true,"prerelease":true},
				{"tag_name":"ui-v0.1.16-beta","html_url":"https://github.com/example/ui","prerelease":true}
			]`,
			latestUI:   "ui-v0.1.16-beta",
			wantUpdate: true,
		},
		{
			name:     "standalone CLI release alone",
			status:   http.StatusOK,
			releases: `[{"tag_name":"v1.8.2","html_url":"https://github.com/example/cli"}]`,
		},
		{
			name:      "UI release lookup failed",
			status:    http.StatusBadGateway,
			wantError: "release list request failed with status 502",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var requests []string
			releaseServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = fmt.Fprint(w, tt.releases)
			}))
			t.Cleanup(releaseServer.Close)

			releaseURL := releaseServer.URL + "/releases"
			defaultTransport := http.DefaultTransport
			http.DefaultTransport = uiReleaseTestTransport(func(r *http.Request) (*http.Response, error) {
				requests = append(requests, r.URL.String())
				if r.Method != http.MethodGet || r.URL.String() != releaseURL {
					return nil, errors.New("test attempted an unexpected release lookup")
				}
				return releaseServer.Client().Transport.RoundTrip(r)
			})
			t.Cleanup(func() { http.DefaultTransport = defaultTransport })

			server, err := NewServer(Options{
				ConfigBaseDir: t.TempDir(),
				Version:       currentUI,
				UIReleasesURL: releaseURL,
				Gateway:       &fakeGateway{},
				Store:         newFakeStore(),
			})
			if err != nil {
				t.Fatalf("NewServer: %v", err)
			}
			response := httptest.NewRecorder()
			server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/update/check", nil))
			if response.Code != http.StatusOK {
				t.Fatalf("update check returned %d: %s", response.Code, response.Body.String())
			}
			if len(requests) != 1 || requests[0] != releaseURL {
				t.Fatalf("release lookups = %v, want one UI lookup at %q", requests, releaseURL)
			}

			var envelope struct {
				OK   bool `json:"ok"`
				Data struct {
					UI   UpdateChannelResult        `json:"ui"`
					Core map[string]json.RawMessage `json:"core"`
				} `json:"data"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
				t.Fatalf("decode update check: %v", err)
			}
			ui := envelope.Data.UI
			if !envelope.OK || ui.CurrentVersion != currentUI || ui.Platform != platform ||
				ui.LatestVersion != tt.latestUI || ui.UpdateAvailable != tt.wantUpdate || ui.Error != tt.wantError {
				t.Fatalf("unexpected UI release status: %+v", ui)
			}
			if tt.wantUpdate && !strings.HasSuffix(ui.ReleaseURL, "/ui") {
				t.Fatalf("UI release URL = %q, want the eligible UI release page", ui.ReleaseURL)
			}
			core := envelope.Data.Core
			if len(core) != 3 || string(core["current_version"]) != `"v1.9.5"` ||
				string(core["platform"]) != fmt.Sprintf("%q", platform) || string(core["update_available"]) != "false" {
				t.Fatalf("expected only installed core version, platform and update_available=false, got %s", response.Body.String())
			}
		})
	}
}
