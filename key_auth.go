package ipgw

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/UnbalancedCat/ipgw-meta/internal/srun"
	securetransport "github.com/UnbalancedCat/ipgw-meta/internal/transport"
)

const gatewayKeyMaxLength = 512

func (c *Client) gatewayKeyLogin(ctx context.Context, request LoginRequest) (LoginResult, error) {
	if isNilInterface(request.Credentials) {
		return LoginResult{}, newError(CodeConfig, "gateway key login requires a credential provider", false, nil)
	}
	if err := requireHTTPS(c.endpoints.gatewayKey); err != nil {
		return LoginResult{}, protocolError("gateway_key", err.Error())
	}

	credential, err := request.Credentials.Credential(ctx, CredentialRequest{
		Username: request.ExpectedUsername,
		Purpose:  CredentialPurposeGatewayKey,
	})
	if err != nil {
		return LoginResult{}, wrapError(CodeConfig, "credential provider failed", false, err)
	}
	key := strings.TrimSpace(credential.Password)
	if key == "" || len(key) > gatewayKeyMaxLength || strings.ContainsAny(key, "\r\n\t ") {
		return LoginResult{}, newError(CodeConfig, "credential provider returned an invalid gateway key", false, nil)
	}

	target := cloneURL(c.endpoints.gatewayKey)
	query := target.Query()
	query.Set("key", key)
	target.RawQuery = query.Encode()

	// Use a fresh client with rejectRedirect so the key query parameter is
	// never forwarded across redirects and no cookies are shared.
	httpClient := c.newHTTPClient(nil)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), http.NoBody)
	if err != nil {
		return LoginResult{}, newError(CodeInvalidArgument, "could not construct gateway key request", false, nil)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		if errors.Is(err, errRedirectRejected) {
			return LoginResult{}, protocolError("gateway_key", "gateway key endpoint attempted an unexpected redirect")
		}
		// wrapError discards the underlying *url.Error so ?key=<KEY> is never leaked.
		return LoginResult{}, wrapError(CodeNetwork, "gateway key request failed", true, err)
	}
	defer resp.Body.Close()

	data, readErr := securetransport.ReadAll(resp.Body, apiResponseLimit)
	if readErr != nil {
		if errors.Is(readErr, securetransport.ErrResponseTooLarge) {
			return LoginResult{}, protocolError("gateway_key", "gateway key response exceeded the safe limit")
		}
		return LoginResult{}, wrapError(CodeNetwork, "could not read gateway key response", true, readErr)
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return LoginResult{}, newError(CodeAuthentication, "gateway rejected key authentication", false, nil)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return LoginResult{}, newError(CodeNetwork, "gateway key endpoint returned an unexpected HTTP status", resp.StatusCode >= 500, nil)
	}

	parsed, parseErr := srun.ParseGatewayKeyResponse(data)
	if parseErr != nil {
		return LoginResult{}, protocolError("gateway_key", "gateway key response is not recognized")
	}
	if parsed.Outcome == srun.GatewayKeyRejected {
		return LoginResult{}, srunAuthenticationError(parsed.Reason, "gateway rejected key authentication")
	}

	status, err := c.verifyStatus(ctx, c.newHTTPClient(nil), SessionOnline, request.ExpectedUsername)
	if err != nil {
		return LoginResult{}, err
	}
	return LoginResult{Outcome: LoginLoggedIn, Status: status}, nil
}

func srunAuthenticationError(reason srun.BusinessFailureReason, message string) *Error {
	err := newError(CodeAuthentication, message, false, nil)
	switch reason {
	case srun.ReasonArrearage:
		err.Details.HelpID = HelpIDArrearage
	case srun.ReasonReconnectRequired:
		err.Details.HelpID = HelpIDReconnect
	case srun.ReasonDeviceLimit:
		err.Details.HelpID = HelpIDDeviceLimit
	}
	return err
}
