package ipgw

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestLoginSwitchChecksDependenciesBeforeLogout(t *testing.T) {
	cases := []struct {
		name     string
		method   AuthMethod
		wantCode ErrorCode
	}{
		{name: "password_missing_credentials", method: AuthMethodPassword, wantCode: CodeConfig},
		{name: "key_missing_credentials", method: AuthMethodKey, wantCode: CodeConfig},
		{name: "qr_missing_interactions", method: AuthMethodTerminalQR, wantCode: CodeInteractionRequired},
		{name: "sms_missing_interactions", method: AuthMethodSMS, wantCode: CodeInteractionRequired},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			logoutCalled := false
			tr := roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch req.URL.Path {
				case "/cgi-bin/rad_user_info":
					return testResponse(req, http.StatusOK, "existing-user,100,200,0,0,0,0,0,10.0.0.2", ""), nil
				case "/cgi-bin/srun_portal":
					logoutCalled = true
					return testResponse(req, http.StatusOK, `{"error":"ok"}`, "application/json"), nil
				default:
					t.Fatalf("unexpected request path %s", req.URL.Path)
					return nil, nil
				}
			})

			client, err := NewClient(WithRoundTripper(tr))
			if err != nil {
				t.Fatal(err)
			}
			_, err = client.Login(context.Background(), LoginRequest{
				Method:           tc.method,
				ExpectedUsername: "target-user",
				Switch:           SwitchLogoutExisting,
			})
			if err == nil {
				t.Fatalf("expected error %s, got nil", tc.wantCode)
			}
			var sdkErr *Error
			if !errors.As(err, &sdkErr) || sdkErr.Code != tc.wantCode {
				t.Fatalf("got err=%v, want code %s", err, tc.wantCode)
			}
			if logoutCalled {
				t.Fatalf("logoutOnline must not be called before validating login dependencies")
			}
		})
	}
}

func TestLoginCASResponseNilRequestDoesNotPanic(t *testing.T) {
	tr := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/cgi-bin/rad_user_info":
			return testResponse(req, http.StatusOK, "not_online_error", ""), nil
		case "/":
			return testResponse(req, http.StatusOK, "ac_id=1", ""), nil
		case "/tpass/login":
			// Intentionally return nil Request to simulate custom RoundTrippers.
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader("<html><body>not a cas form</body></html>")),
				Request:    nil,
			}, nil
		default:
			return testResponse(req, http.StatusNotFound, "not found", ""), nil
		}
	})

	client, err := NewClient(WithRoundTripper(tr))
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Login(context.Background(), LoginRequest{
		Method:           AuthMethodPassword,
		ExpectedUsername: "user-1",
		Credentials: CredentialProviderFunc(func(context.Context, CredentialRequest) (Credential, error) {
			return Credential{Password: "synthetic"}, nil
		}),
	})
	if err == nil {
		t.Fatal("expected protocol error, got nil")
	}
	var sdkErr *Error
	if !errors.As(err, &sdkErr) || sdkErr.Code != CodeProtocolChanged || sdkErr.Details.ProtocolPart != "cas_login" {
		t.Fatal("unrecognized login page should identify the CAS stage")
	}
}

func TestUnrecognizedActivationReportsStage(t *testing.T) {
	calls := 0
	client, err := NewClient(WithRoundTripper(roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		return testResponse(req, http.StatusOK, "unrecognized", ""), nil
	})))
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.finishActivation(t.Context(), &http.Client{}, AuthMethodPassword, "sample-target", "1", "")
	var sdkErr *Error
	if calls != 1 || !errors.As(err, &sdkErr) || sdkErr.Code != CodeProtocolChanged || sdkErr.Details.ProtocolPart != "gateway_activation" {
		t.Fatal("unrecognized activation should report the activation stage and stop")
	}
}

func TestQRPollRespectsDeadlineWithoutOvershoot(t *testing.T) {
	polls := 0
	tr := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/cgi-bin/rad_user_info":
			return testResponse(req, http.StatusOK, "not_online_error", ""), nil
		case "/":
			return testResponse(req, http.StatusOK, "ac_id=1", ""), nil
		case "/tpass/login":
			return testResponse(req, http.StatusOK, `<html><body><form id="loginForm" action="/tpass/login"></form></body></html>`, ""), nil
		case "/tpass/qrLogin":
			switch req.URL.Query().Get("action") {
			case "create":
				return testResponse(req, http.StatusOK, `{"status":"ok","token":"tok-1","qrUrl":"https://pass.neu.edu.cn/tpass/qrLogin?action=scan&t=tok-1"}`, ""), nil
			case "check":
				polls++
				return testResponse(req, http.StatusOK, `{"status":"waiting"}`, ""), nil
			}
			return testResponse(req, http.StatusNotFound, "not found", ""), nil
		default:
			return testResponse(req, http.StatusNotFound, "not found", ""), nil
		}
	})

	client, err := NewClient(WithRoundTripper(tr))
	if err != nil {
		t.Fatal(err)
	}
	client.pollInterval = 500 * time.Millisecond
	client.qrLifetime = 40 * time.Millisecond
	start := time.Now()
	_, err = client.Login(context.Background(), LoginRequest{
		Method:           AuthMethodTerminalQR,
		QRProvider:       QRProviderNEU,
		ExpectedUsername: "user-1",
		Interactions: InteractionHandlerFunc(func(context.Context, QRCodePrompt) error {
			return nil
		}),
	})
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("expected QR expiration error, got nil")
	}
	var sdkErr *Error
	if !errors.As(err, &sdkErr) || sdkErr.Code != CodeInteractionRequired {
		t.Fatalf("got err=%v, want CodeInteractionRequired", err)
	}
	if elapsed > 300*time.Millisecond {
		t.Fatalf("QR poll overshot deadline: elapsed=%v, want <= 300ms", elapsed)
	}
	if polls != 1 {
		t.Fatalf("expected 1 poll before deadline expiry, got %d", polls)
	}
}

func TestDashboardRefreshFailureInvalidatesCache(t *testing.T) {
	homeCalls := 0
	tr := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case dashboardSSOPath:
			return testResponse(req, http.StatusOK, "ok", "text/html"), nil
		case dashboardHomePath:
			homeCalls++
			if homeCalls == 1 {
				return testResponse(req, http.StatusOK, syntheticDashboardHomeHTML("user-1", "测试用户", "tok-123", []string{
					syntheticDeviceRow(1, "1001", "10.0.0.2", "2026-01-01 00:00:00", "校内"),
				}), "text/html"), nil
			}
			return testResponse(req, http.StatusInternalServerError, "server error", "text/html"), nil
		default:
			return testResponse(req, http.StatusNotFound, "not found", ""), nil
		}
	})

	client, err := NewClient(WithRoundTripper(tr))
	if err != nil {
		t.Fatal(err)
	}
	sess, err := client.OpenDashboard(context.Background(), DashboardAuthRequest{
		Method:           AuthMethodPassword,
		ExpectedUsername: "user-1",
		Credentials: CredentialProviderFunc(func(context.Context, CredentialRequest) (Credential, error) {
			return Credential{Password: "synthetic"}, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()

	if err := sess.Refresh(context.Background()); err == nil {
		t.Fatal("expected Refresh to fail on 500 response")
	}
	if _, err := sess.ListSessions(context.Background()); err == nil {
		t.Fatal("expected ListSessions after failed Refresh to re-fetch and fail instead of returning stale cache")
	}
}

func TestDashboardKickCanceledOverridesEarlierItemError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	kickCalls := 0
	tr := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case dashboardSSOPath:
			return testResponse(req, http.StatusOK, "ok", "text/html"), nil
		case dashboardHomePath:
			return testResponse(req, http.StatusOK, syntheticDashboardHomeHTML("user-1", "测试用户", "tok-123", []string{
				syntheticDeviceRow(1, "1001", "10.0.0.2", "2026-01-01 00:00:00", "校内"),
			}), "text/html"), nil
		case dashboardKickPath:
			kickCalls++
			if kickCalls == 1 {
				cancel()
				return testResponse(req, http.StatusInternalServerError, "fail", "text/html"), nil
			}
			return nil, context.Canceled
		default:
			return testResponse(req, http.StatusNotFound, "not found", ""), nil
		}
	})

	client, err := NewClient(WithRoundTripper(tr))
	if err != nil {
		t.Fatal(err)
	}
	sess, err := client.OpenDashboard(context.Background(), DashboardAuthRequest{
		Method:           AuthMethodPassword,
		ExpectedUsername: "user-1",
		Credentials: CredentialProviderFunc(func(context.Context, CredentialRequest) (Credential, error) {
			return Credential{Password: "synthetic"}, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()

	res, err := sess.KickSessions(ctx, []string{"1001", "1002"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled to propagate, got err=%v", err)
	}
	if len(res.Items) != 1 || res.Failed != 1 {
		t.Fatalf("expected 1 failed item preserved before cancellation, got %+v", res)
	}
}
