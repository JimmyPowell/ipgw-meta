package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptrace"
	"path/filepath"
	"strings"
	"testing"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

type traceRoundTrip func(*http.Request) (*http.Response, error)

func (f traceRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDoctorTrace(t *testing.T) {
	for _, tc := range []struct {
		scenario, stage string
		exit            int
		fake            bool
	}{
		{"dns", "dns", 3, false}, {"tcp", "tcp", 3, false}, {"fake", "tcp", 3, true},
		{"tls", "tls", 3, false}, {"reused", "http", 3, false}, {"response", "http", 3, false},
		{"parse", "gateway_parse", 6, false}, {"missing", "unknown", 3, false},
		{"offline", "", 0, false},
	} {
		t.Run(tc.scenario, func(t *testing.T) {
			var out, diag bytes.Buffer
			calls := 0
			code := Execute(t.Context(), Options{Mode: ModeMeta, Args: []string{"doctor", "--probe", "--json", "--config", filepath.Join(t.TempDir(), "new", "config.yaml")}, Out: &out, Err: &diag,
				NewGateway: func(paths config.Paths) Gateway {
					return app.NewObserved(paths, nil, io.Discard, func(http.RoundTripper) http.RoundTripper {
						return traceRoundTrip(func(req *http.Request) (*http.Response, error) {
							calls++
							tr := httptrace.ContextClientTrace(req.Context())
							if tr == nil || req.Method != "GET" {
								t.Fatal("missing trace or unexpected request")
							}
							switch tc.scenario {
							case "dns":
								tr.DNSStart(httptrace.DNSStartInfo{})
							case "tcp":
								tr.ConnectStart("tcp", "192.0.2.1:443")
							case "fake":
								tr.ConnectStart("tcp", "198.18.0.1:443")
							case "tls":
								tr.TLSHandshakeStart()
							case "reused":
								tr.GotConn(httptrace.GotConnInfo{Reused: true})
							case "response", "parse", "offline":
								status, body := 200, "invalid"
								if tc.scenario == "response" {
									status = 503
								}
								if tc.scenario == "offline" {
									tr.ConnectStart("tcp", "198.18.0.1:443")
									body = "not_online_error"
								}
								return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
							}
							return nil, errors.New("untrusted detail")
						})
					})
				}})
			raw := out.String()
			if code != tc.exit || calls != 1 || diag.Len() != 0 || strings.Contains(raw, "198.18.") || strings.Contains(raw, "untrusted detail") {
				t.Fatalf("exit=%d calls=%d result=%s", code, calls, raw)
			}
			obj := decodeSingleEnvelope(t, out.Bytes())
			var report map[string]any
			if code == 0 {
				report = objectField(t, obj, "data")
			} else {
				report = objectField(t, objectField(t, objectField(t, obj, "error"), "details"), "doctor")
			}
			checks := report["checks"].([]any)
			gateway := checks[len(checks)-1].(map[string]any)
			stage, _ := gateway["failure_stage"].(string)
			if stage != tc.stage || (gateway["suspected_fake_ip"] == true) != tc.fake || (code == 0 && !strings.Contains(raw, "session=offline")) {
				t.Fatalf("gateway=%v", gateway)
			}
		})
	}
}

func TestProbeTimeoutDoesNotSuggestItself(t *testing.T) {
	gw := &recordingGateway{statusFunc: func(context.Context, app.RequestOptions) (ipgw.Status, error) {
		return ipgw.Status{}, context.DeadlineExceeded
	}}
	code, _, diag := executeWithRecordingGateway(t.Context(), ModeMeta, []string{"doctor", "--probe", "--config", filepath.Join(t.TempDir(), "new", "config.yaml")}, false, gw)
	if code != 3 || strings.Contains(diag, "doctor --probe") || !strings.Contains(diag, networkFAQ) {
		t.Fatal(code, diag)
	}
}

func TestDoctorNeverReadsEnvCredential(t *testing.T) {
	store := config.Store{Path: filepath.Join(t.TempDir(), "private", "config.yaml")}
	cfg := config.Default()
	cfg.DefaultProfile = "alias"
	cfg.Profiles["alias"] = config.Profile{Username: "sample-user", Credential: config.CredentialRef{Provider: config.ProviderEnv, Reference: "LOCAL_REF"}}
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	gw := &recordingGateway{}
	exit := Execute(t.Context(), Options{
		Mode: ModeMeta, Args: []string{"doctor", "--json", "--config", store.Path}, Out: &out,
		NewGateway:      func(config.Paths) Gateway { return gw },
		ProviderOptions: &config.ProviderOptions{LookupEnv: func(string) (string, bool) { t.Fatal("unexpected credential lookup"); return "", false }},
	})
	if exit != 0 || gw.statusCalls != 0 || !strings.Contains(out.String(), "env values not checked") || strings.Contains(out.String(), "sample-user") || strings.Contains(out.String(), "LOCAL_REF") {
		t.Fatal("unexpected offline report")
	}
}
