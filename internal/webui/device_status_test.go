package webui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
)

type kickGateway struct {
	fakeGateway
	dash *kickDashboard
}

func (g *kickGateway) OpenDashboard(context.Context, app.DashboardOptions) (app.DashboardSession, error) {
	return g.dash, nil
}

type kickDashboard struct {
	app.DashboardSession
	result ipgw.SessionKickResult
	err    error
}

func (d *kickDashboard) KickAllSessions(context.Context) (ipgw.SessionKickResult, error) {
	return d.result, d.err
}

func (d *kickDashboard) Close() error { return nil }

func TestSessionsKickReportsCompletedRemovalsOnError(t *testing.T) {
	for _, tc := range []struct {
		name string
		done int
		fail bool
	}{
		{"complete", 2, false},
		{"partial", 1, true},
		{"failed", 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := &kickDashboard{result: ipgw.SessionKickResult{Succeeded: tc.done}}
			if tc.fail {
				d.result.Items = []ipgw.SessionKickItem{{SessionID: "synthetic-item"}}
				d.result.Failed = 1
				d.err = &ipgw.Error{Code: ipgw.CodeNetwork, Message: "interrupted", Retryable: true}
			}
			s := testBillServer(t, "", newFakeStore(), &kickGateway{dash: d})
			rec := trendRequest(s, http.MethodPost, "/api/v1/sessions/kick", map[string]any{
				"profile": "campus", "all": true, "confirm": true,
			})
			var env struct {
				OK    bool                    `json:"ok"`
				Data  *ipgw.SessionKickResult `json:"data"`
				Error *struct {
					Code      string `json:"code"`
					Retryable bool   `json:"retryable"`
					Succeeded int    `json:"succeeded"`
				} `json:"error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
				t.Fatal(err)
			}
			if !tc.fail {
				if rec.Code != http.StatusOK || !env.OK || env.Data == nil || env.Data.Succeeded != tc.done || env.Error != nil {
					t.Fatal("unexpected success envelope")
				}
				return
			}
			if rec.Code != http.StatusBadGateway || env.OK || env.Data != nil || env.Error == nil ||
				env.Error.Code != string(ipgw.CodeNetwork) || !env.Error.Retryable || env.Error.Succeeded != tc.done {
				t.Fatalf("unexpected kick error or success count, HTTP %d", rec.Code)
			}
			if strings.Contains(rec.Body.String(), "synthetic-item") || strings.Contains(rec.Body.String(), `"succeeded"`) != (tc.done > 0) {
				t.Fatal("only non-zero completed counts belong in a partial failure")
			}
		})
	}
}

func TestStatusProbeWindowOnlyTagsSSE(t *testing.T) {
	orig := activeLocalIPv4Lister
	activeLocalIPv4Lister = func() ([]string, error) { return nil, nil }
	t.Cleanup(func() { activeLocalIPv4Lister = orig })
	s := testBillServer(t, "", newFakeStore(), &fakeGateway{})
	events, cancel := s.Broker().Subscribe()
	defer cancel()
	for input, want := range map[string]uint32{"42": 42, "": 0, "invalid": 0, "4294967296": 0} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/status?profile=campus", nil)
		req.Header.Set("X-Status-Window", input)
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "probe_window") {
			t.Fatal("probe tag changed the HTTP response")
		}
		select {
		case ev := <-events:
			st, ok := ExtractStatusPayload(ev.Data)
			if ev.Type != EventStatus || !ok || st.ProbeWindow != want || st.Session != ipgw.SessionUnknown {
				t.Fatalf("wrong status event for %q", input)
			}
			payload, err := marshalSSE(ev)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(payload), `"probe_window"`) != (want != 0) {
				t.Fatalf("unexpected SSE tag for %q", input)
			}
		default:
			t.Fatal("missing status event")
		}
	}
}
