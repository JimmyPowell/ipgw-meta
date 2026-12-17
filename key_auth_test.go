package ipgw

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestGatewayKeyLoginSuccessAndPreflightGuards(t *testing.T) {
	const (
		username       = "20250001"
		syntheticInput = "synthetic-canary-one"
	)

	online := false
	keyCalls := 0
	credCalls := 0
	var observedPurpose CredentialPurpose
	var events []Event

	rt := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Scheme != "https" {
			t.Fatalf("non-HTTPS request in gateway key flow: %s", req.URL.Redacted())
		}
		switch req.URL.Path {
		case "/cgi-bin/rad_user_info":
			if online {
				return testResponse(req, http.StatusOK, `{"error":"ok","user_name":"`+username+`","online_ip":"10.0.0.8"}`, ""), nil
			}
			return testResponse(req, http.StatusOK, `not_online_error`, ""), nil
		case "/ipgw-key/ippass":
			keyCalls++
			if req.URL.Query().Get("key") != syntheticInput {
				t.Fatal("gateway key query parameter mismatch")
			}
			online = true
			return testResponse(req, http.StatusOK, `{"code":0,"message":"success"}`, ""), nil
		default:
			return nil, fmt.Errorf("unexpected request: %s", req.URL.Redacted())
		}
	})

	client, err := NewClient(
		WithRoundTripper(rt),
		WithObserver(ObserverFunc(func(_ context.Context, e Event) { events = append(events, e) })),
	)
	if err != nil {
		t.Fatal(err)
	}
	client.verifyDelay = 0

	provider := CredentialProviderFunc(func(_ context.Context, req CredentialRequest) (Credential, error) {
		credCalls++
		observedPurpose = req.Purpose
		return Credential{Password: syntheticInput}, nil
	})

	// 1. Offline -> logs in via key and verifies status.
	res, err := client.Login(context.Background(), LoginRequest{
		Method:           AuthMethodKey,
		ExpectedUsername: username,
		Credentials:      provider,
	})
	if err != nil || res.Outcome != LoginLoggedIn || res.Status.Username != username || keyCalls != 1 || credCalls != 1 {
		t.Fatalf("key login = (%#v, %v), keyCalls=%d credCalls=%d", res, err, keyCalls, credCalls)
	}
	if observedPurpose != CredentialPurposeGatewayKey {
		t.Fatalf("CredentialPurpose = %q, want %q", observedPurpose, CredentialPurposeGatewayKey)
	}

	// 2. Already online -> returns already_online WITHOUT reading credential or hitting /ipgw-key/ippass.
	res, err = client.Login(context.Background(), LoginRequest{
		Method:           AuthMethodKey,
		ExpectedUsername: username,
		Credentials:      provider,
	})
	if err != nil || res.Outcome != LoginAlreadyOnline || keyCalls != 1 || credCalls != 1 {
		t.Fatalf("already_online = (%#v, %v), keyCalls=%d credCalls=%d", res, err, keyCalls, credCalls)
	}

	// 3. Different account online with default SwitchRefuse -> session_conflict without reading key.
	_, err = client.Login(context.Background(), LoginRequest{
		Method:           AuthMethodKey,
		ExpectedUsername: "other-user",
		Credentials:      provider,
	})
	if !IsCode(err, CodeSessionConflict) || credCalls != 1 {
		t.Fatalf("conflict = %v (code=%q), credCalls=%d", err, CodeOf(err), credCalls)
	}

	encodedEvents, _ := json.Marshal(events)
	if strings.Contains(string(encodedEvents), syntheticInput) {
		t.Fatalf("observer leaked canary: %s", encodedEvents)
	}
}

func TestGatewayKeyDoesNotLeakInTransportErrorsAndMapsHelpID(t *testing.T) {
	const syntheticInput = "synthetic-canary-two"

	t.Run("transport error strips URL with key", func(t *testing.T) {
		rt := roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Path == "/cgi-bin/rad_user_info" {
				return testResponse(req, http.StatusOK, "not_online_error", ""), nil
			}
			return nil, fmt.Errorf("Get %q: dial tcp timeout", req.URL.String())
		})
		client, _ := NewClient(WithRoundTripper(rt))
		_, err := client.Login(context.Background(), LoginRequest{
			Method:           AuthMethodKey,
			ExpectedUsername: "alice",
			Credentials: CredentialProviderFunc(func(context.Context, CredentialRequest) (Credential, error) {
				return Credential{Password: syntheticInput}, nil
			}),
		})
		if !IsCode(err, CodeNetwork) {
			t.Fatalf("code = %q, want network", CodeOf(err))
		}
		assertErrorDoesNotContain(t, err, syntheticInput)
		encoded, _ := json.Marshal(err)
		if strings.Contains(string(encoded), syntheticInput) {
			t.Fatalf("JSON error leaked canary: %s", encoded)
		}
	})

	t.Run("business rejection maps redacted help_id without upstream text", func(t *testing.T) {
		for _, tc := range []struct {
			body   string
			HelpID string
		}{
			{`{"code":1,"message":"E2616: Arrearage users. RAW-UPSTREAM-CANARY"}`, HelpIDArrearage},
			{`{"code":1,"message":"no_response_data_error RAW-UPSTREAM-CANARY"}`, HelpIDReconnect},
			{`{"code":1,"message":"E2620: online_num_error RAW-UPSTREAM-CANARY"}`, HelpIDDeviceLimit},
		} {
			rt := roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if req.URL.Path == "/cgi-bin/rad_user_info" {
					return testResponse(req, http.StatusOK, "not_online_error", ""), nil
				}
				return testResponse(req, http.StatusOK, tc.body, ""), nil
			})
			client, _ := NewClient(WithRoundTripper(rt))
			_, err := client.Login(context.Background(), LoginRequest{
				Method:           AuthMethodKey,
				ExpectedUsername: "alice",
				Credentials: CredentialProviderFunc(func(context.Context, CredentialRequest) (Credential, error) {
					return Credential{Password: syntheticInput}, nil
				}),
			})
			var sdkErr *Error
			if !errors.As(err, &sdkErr) || sdkErr.Code != CodeAuthentication || sdkErr.Details.HelpID != tc.HelpID {
				t.Fatalf("body=%s -> err=%#v, want auth/%q", tc.body, sdkErr, tc.HelpID)
			}
			assertErrorDoesNotContain(t, err, "RAW-UPSTREAM-CANARY")
			assertErrorDoesNotContain(t, err, syntheticInput)
		}
	})

	t.Run("redirect rejected with gateway_key protocol_part", func(t *testing.T) {
		rt := roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Path == "/cgi-bin/rad_user_info" {
				return testResponse(req, http.StatusOK, "not_online_error", ""), nil
			}
			return testResponse(req, http.StatusFound, "", "https://evil.invalid/steal"), nil
		})
		client, _ := NewClient(WithRoundTripper(rt))
		_, err := client.Login(context.Background(), LoginRequest{
			Method:           AuthMethodKey,
			ExpectedUsername: "alice",
			Credentials: CredentialProviderFunc(func(context.Context, CredentialRequest) (Credential, error) {
				return Credential{Password: syntheticInput}, nil
			}),
		})
		var sdkErr *Error
		if !errors.As(err, &sdkErr) || sdkErr.Code != CodeProtocolChanged || sdkErr.Details.ProtocolPart != "gateway_key" {
			t.Fatalf("redirect err = %#v, want protocol_changed/gateway_key", sdkErr)
		}
	})
}
