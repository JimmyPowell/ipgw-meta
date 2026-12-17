package cli

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
	"github.com/UnbalancedCat/ipgw-meta/internal/castest"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

// A failed switch can leave the outlet offline even before CAS is contacted.
// Exercise the real CLI, service and SDK against an in-memory transport only.
func TestSwitchFailureClassification(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	form := `<form id="loginForm" action="/tpass/submit"><input name="lt" value="x"><input name="execution" value="y"></form>`
	page := form + "<script>" + castest.LoginScript(base64.StdEncoding.EncodeToString(der)) + "</script>"
	store := config.Store{Path: filepath.Join(t.TempDir(), "settings", "config.yaml")}
	cfg := config.Default()
	cfg.Profiles["campus"] = config.Profile{Username: "sample-target", Credential: config.CredentialRef{Provider: config.ProviderEnv, Reference: "IPGW_SWITCH_TEST"}}
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	t.Setenv("IPGW_SWITCH_TEST", rand.Text())

	for _, tc := range []struct {
		name, reply string
		exit        int
		code        ipgw.ErrorCode
		help, part  string
	}{
		{"refused", form + `<div role="alert">账号或密码错误</div>`, 4, ipgw.CodeAuthentication, ipgw.HelpIDCASCredentials, ""},
		{"generic", `{"message":"authentication failed"}`, 4, ipgw.CodeAuthentication, "", ""},
		{"unknown", form + `<div hidden>密码错误</div>`, 6, ipgw.CodeProtocolChanged, "", "cas_login"},
		{"invalid", `{"message":"invalid credential","message":true}`, 6, ipgw.CodeProtocolChanged, "", "cas_login"},
		{"logout_unconfirmed", "", 6, ipgw.CodeProtocolChanged, "", "gateway_logout"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			online := true
			posts, logouts := 0, 0
			transport := traceRoundTrip(func(r *http.Request) (*http.Response, error) {
				var body string
				switch r.URL.Path {
				case "/cgi-bin/rad_user_info":
					body = "not_online_error"
					if online {
						body = `{"error":"ok","user_name":"sample-origin","online_ip":"192.0.2.1"}`
					}
				case "/cgi-bin/srun_portal":
					logouts++
					online = false
					body = `ipgw_logout({"ecode":0})`
					if tc.part == "gateway_logout" {
						body = "unrecognized"
					}
				case "/":
					body = "ac_id=1"
				case "/tpass/login":
					body = page
				case "/tpass/submit":
					if online || r.Method != http.MethodPost || r.URL.Scheme != "https" {
						t.Fatal("unexpected CAS submission")
					}
					posts++
					body = tc.reply
				default:
					t.Fatal("unexpected request")
				}
				return &http.Response{Request: r, StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
			})
			var out, diag bytes.Buffer
			var svc *app.Service
			exit := Execute(t.Context(), Options{Mode: ModeMeta, Args: []string{"--config", store.Path, "--json", "--profile", "campus", "login", "--switch"}, Out: &out, Err: &diag,
				NewGateway: func(paths config.Paths) Gateway {
					svc = app.NewObserved(paths, nil, io.Discard, func(http.RoundTripper) http.RoundTripper { return transport })
					return svc
				}})
			if exit != tc.exit || diag.Len() != 0 {
				t.Fatalf("exit=%d want %d, logouts=%d submissions=%d", exit, tc.exit, logouts, posts)
			}
			env := decodeSingleEnvelope(t, out.Bytes())
			assertEnvelopeXOR(t, env, false)
			failure := objectField(t, env, "error")
			details := objectField(t, failure, "details")
			part, _ := details["protocol_part"].(string)
			help, _ := details["help_id"].(string)
			if env["command"] != "login" || failure["code"] != string(tc.code) || help != tc.help || part != tc.part {
				t.Fatalf("unexpected classification, help ID or stage for %s (exit %d, missing stage=%t)", tc.name, exit, part == "")
			}
			for _, marker := range []string{"sample-target", "sample-origin", "IPGW_SWITCH_TEST", "192.0.2.1", "密码错误", "invalid credential", "<form", "unrecognized"} {
				if strings.Contains(out.String(), marker) {
					t.Fatal("sensitive or raw upstream data in error")
				}
			}
			status, err := svc.Status(t.Context(), app.RequestOptions{Profile: "campus"})
			wantPosts := 1
			if tc.part == "gateway_logout" {
				wantPosts = 0
			}
			if err != nil || status.Session != ipgw.SessionOffline || logouts != 1 || posts != wantPosts {
				t.Fatalf("expected offline, one logout and %d submissions", wantPosts)
			}
		})
	}
}

func TestSwitchProtocolAdvice(t *testing.T) {
	for part, hint := range map[string]string{"gateway_logout": "网关注销", "cas_login": "统一身份认证", "gateway_activation": "网关激活"} {
		var out, diag bytes.Buffer
		r := renderer{mode: outputHuman, out: &out, err: &diag}
		failure := &ipgw.Error{Code: ipgw.CodeProtocolChanged, Message: wireCanary, Details: ipgw.ErrorDetails{ProtocolPart: part}}
		if r.failure("login", fmt.Errorf("%s: %w", wireCanary, failure)) != 6 || out.Len() != 0 || !strings.Contains(diag.String(), hint) || strings.Contains(diag.String(), wireCanary) {
			t.Fatalf("unexpected human diagnostic for %s", part)
		}
	}
}
