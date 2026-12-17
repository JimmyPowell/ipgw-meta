package ipgw

import (
	"errors"
	"fmt"
	"testing"

	"github.com/UnbalancedCat/ipgw-meta/internal/cas"
)

func TestBusinessHelpIDOf(t *testing.T) {
	for _, id := range []string{HelpIDDeviceLimit, HelpIDArrearage, HelpIDReconnect, HelpIDCASCredentials} {
		e := &Error{Code: CodeAuthentication, Details: ErrorDetails{HelpID: id}}
		if BusinessHelpIDOf(fmt.Errorf("wrapped: %w", e)) != id {
			t.Fatal(id)
		}
		e.Code = CodeConfig
		if BusinessHelpIDOf(e) != "" {
			t.Fatal("wrong error code")
		}
	}
	for _, e := range []error{nil, errors.New("unknown"), &Error{Code: CodeAuthentication, Details: ErrorDetails{HelpID: "UNKNOWN"}}} {
		if BusinessHelpIDOf(e) != "" {
			t.Fatal("unexpected help ID")
		}
	}
	for _, tc := range []struct{ text, id string }{{"authentication failed", ""}, {"invalid credential", HelpIDCASCredentials}, {"账号或密码错误", HelpIDCASCredentials}} {
		reason, err := cas.ClassifyAuthenticationFailure([]byte(tc.text))
		if err != nil || reason == cas.NoFailure || BusinessHelpIDOf(casRejection(reason)) != tc.id {
			t.Fatal("wrong classification", tc.id)
		}
	}
}
