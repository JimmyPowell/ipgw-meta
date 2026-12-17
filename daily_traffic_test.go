package ipgw

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
)

func TestDailyTrafficReadOnly(t *testing.T) {
	ctx := context.Background()
	page := `<title>按天流量统计</title><script>
 var data = {"category":["2026-12-03","2026-12-04"],"series":[1234567.89,0]};
 </script>`
	status := http.StatusOK
	calls := 0
	rt := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/sso/neusoft/index":
			return testResponse(req, 200, "ok", ""), nil
		case "/home":
			return testResponse(req, 200, syntheticDashboardHomeHTML("alice", "Alice", "daily-fixture", nil), ""), nil
		case "/statistic/index":
			calls++
			if req.Method != "GET" || req.URL.Scheme != "https" || req.URL.RawQuery != "" {
				t.Fatal("unexpected daily request")
			}
			return testResponse(req, status, page, ""), nil
		default:
			return nil, fmt.Errorf("unexpected request")
		}
	})
	c, e := NewClient(WithRoundTripper(rt))
	if e != nil {
		t.Fatal(e)
	}
	auth := DashboardAuthRequest{ExpectedUsername: "alice"}
	rows, e := c.ListDailyTraffic(ctx, auth)
	if e != nil || len(rows) != 2 || rows[0].TrafficBytes != 1234567890 || rows[1].TrafficBytes != 0 || calls != 1 {
		t.Fatal("daily response", rows, e, calls)
	}
	s, e := c.OpenDashboard(ctx, auth)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	page = "<title>changed</title>"
	var sdk *Error
	if _, e = s.ListDailyTraffic(ctx); !IsCode(e, CodeProtocolChanged) || !errors.As(e, &sdk) || sdk.Details.ProtocolPart != "dashboard_log" {
		t.Fatal("changed page", e)
	}
	status = 429
	if _, e = s.ListDailyTraffic(ctx); !IsCode(e, CodeNetwork) {
		t.Fatal("throttling", e)
	}
	status = 403
	if _, e = s.ListDailyTraffic(ctx); !IsCode(e, CodeAuthentication) {
		t.Fatal("authentication", e)
	}
	s.Close()
	if _, e = s.ListDailyTraffic(ctx); !IsCode(e, CodeInvalidArgument) || calls != 4 {
		t.Fatal("closed session", calls, e)
	}
}
