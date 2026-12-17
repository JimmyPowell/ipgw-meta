package ipgw

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"testing"

	"github.com/UnbalancedCat/ipgw-meta/internal/switchguard"
)

func TestAutomaticSwitchRechecksImmediatelyBeforeLogout(t *testing.T) {
	for _, tc := range []struct {
		name      string
		session   string
		wantCheck bool
		wantErr   bool
	}{
		{"different session", "changed-user", true, true},
		{"already online", "target-user", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls, checks int
			client, err := NewClient(WithRoundTripper(roundTripFunc(func(req *http.Request) (*http.Response, error) {
				calls++
				if req.URL.Path != "/cgi-bin/rad_user_info" {
					t.Fatal("operation continued after switch stopped")
				}
				return testResponse(req, http.StatusOK, tc.session+",100,200,0,0,0,0,0,192.0.2.11", ""), nil
			})))
			if err != nil {
				t.Fatal(err)
			}
			changed := errors.New("target changed")
			ctx := switchguard.With(t.Context(), func(_ context.Context, user string, ip netip.Addr) error {
				checks++
				if user != tc.session || ip.String() != "192.0.2.11" {
					t.Fatal("guard did not receive final online identity")
				}
				return changed
			})
			_, err = client.Login(ctx, LoginRequest{
				ExpectedUsername: "target-user",
				Method:           AuthMethodPassword,
				Switch:           SwitchLogoutExisting,
				Credentials: CredentialProviderFunc(func(context.Context, CredentialRequest) (Credential, error) {
					t.Fatal("unexpected credential read")
					return Credential{}, nil
				}),
			})
			if calls != 1 || (checks == 1) != tc.wantCheck || (tc.wantErr && !errors.Is(err, changed)) || (!tc.wantErr && err != nil) {
				t.Fatalf("unexpected preflight result, calls=%d checks=%d err=%v", calls, checks, err)
			}
		})
	}
}
