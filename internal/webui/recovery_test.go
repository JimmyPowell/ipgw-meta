package webui

import (
	"context"
	"errors"
	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
	"github.com/UnbalancedCat/ipgw-meta/internal/keepalive"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestKeepAliveFailureSnapshot(t *testing.T) {
	b := NewEventBroker(30)
	m := NewKeepAliveManager(&fakeGateway{}, newFakeStore(), b, KeepAliveConfig{Enabled: true, IntervalSeconds: 15}, nil)
	w := m.workers["default"]
	now := time.Now()
	for _, tc := range []struct {
		code     ipgw.ErrorCode
		id, hint string
		retry    bool
	}{
		{ipgw.CodeAuthentication, ipgw.HelpIDArrearage, "欠费", false},
		{ipgw.CodeAuthentication, ipgw.HelpIDDeviceLimit, "设备", false},
		{ipgw.CodeAuthentication, ipgw.HelpIDReconnect, "重新连接", false},
		{ipgw.CodeAuthentication, ipgw.HelpIDCASCredentials, "统一认证", false},
		{ipgw.CodeAuthentication, "UNKNOWN", "认证失败", false},
		{ipgw.CodeProtocolChanged, "", "协议", false},
		{ipgw.CodeInternal, "", "内部", false},
		{ipgw.CodeNetwork, "", "网络", false},
		{ipgw.CodeNetwork, "", "等待", true},
	} {
		w.nextChk = &now
		e := &ipgw.Error{Code: tc.code, Message: "do-not-echo", Retryable: tc.retry, Details: ipgw.ErrorDetails{HelpID: tc.id}}
		ch, stop := b.Subscribe()
		delay := m.recordRuleFailure(t.Context(), now, w, w.rule, e)
		ev := <-ch
		stop()
		got := ev.Data.(KeepAliveSnapshot).Rules[0]
		if got.NextCheckAt != nil || got.LastHelpID != ipgw.BusinessHelpIDOf(e) || !strings.Contains(got.LastMessage, tc.hint) || (delay > 0) != tc.retry || (m.Snapshot().AlertCount == 1) == tc.retry {
			t.Fatal(got)
		}
		log := b.Activities()
		if msg := log[len(log)-1].Message; strings.Contains(msg, "do-not-echo") || !strings.Contains(msg, tc.hint) {
			t.Fatal(msg)
		}
		rs := m.NotifyNetworkChanged().Rules[0]
		if rs.LastErrorCode != "" || rs.LastHelpID != "" || rs.State != KeepAliveReconnecting {
			t.Fatal(rs)
		}
	}
	if delay := m.recordRuleFailure(t.Context(), now, w, w.rule, context.DeadlineExceeded); delay == 0 {
		t.Fatal("no timeout retry")
	}
}

func TestDuplicateReservationAndManualHandoff(t *testing.T) {
	for _, bind := range []string{"", "192.0.2.13"} {
		t.Run("route"+bind, func(t *testing.T) {
			isolateKeepAliveLocks(t)
			calls := make(chan struct{}, 8)
			gw := &requestOptionsGateway{onStatus: func(ctx context.Context, _ app.RequestOptions) (ipgw.Status, error) {
				select {
				case calls <- struct{}{}:
				case <-ctx.Done():
				}
				return ipgw.Status{}, &ipgw.Error{Code: ipgw.CodeAuthentication}
			}}
			m := NewKeepAliveManager(gw, newFakeStore(), NewEventBroker(30), KeepAliveConfig{Enabled: true, BindIP: bind}, nil)
			if _, err := m.UpsertRule(KeepAliveRule{ID: "second", BindIP: bind, Enabled: true, AutoSwitch: true}); err != nil {
				t.Fatal(err)
			}
			m.Start(t.Context())
			defer m.Stop()
			wait := func() {
				t.Helper()
				select {
				case <-calls:
				case <-time.After(2 * time.Second):
					t.Fatal("missing status")
				}
			}
			wait()
			for _, s := range []KeepAliveSnapshot{m.Snapshot(), m.TriggerNow("second"), m.NotifyNetworkChanged()} {
				if r := s.Rules[1]; r.LockReason != "duplicate_rule" || r.ConflictRuleID != "default" || r.NextCheckAt != nil {
					t.Fatal(r)
				}
			}
			var cli keepalive.Group
			if release, err := cli.Acquire(bind); !errors.Is(err, keepalive.ErrBusy) {
				if release != nil {
					release()
				}
				t.Fatal("lost reservation")
			}
			if _, err := m.DeleteRule("default"); err != nil {
				t.Fatal(err)
			}
			if m.Snapshot().Rules[0].LockReason != "duplicate_rule" {
				t.Fatal("automatic takeover")
			}
			for len(calls) > 0 {
				<-calls
			}
			if m.TriggerNow("second").Rules[0].LockReason != "" {
				t.Fatal("manual retry blocked")
			}
			wait()
		})
	}
}

func TestExplicitTriggerScopes(t *testing.T) {
	s, err := NewServer(Options{Gateway: &fakeGateway{}, Store: newFakeStore()})
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{"", `{}`, `{"rule_id":null}`, `{"rule_id":" "}`, `{"rule_id":"absent"}`, `{"rule_id":"x","rule_id":""}`, `{"rule_id":""}s`, `{"rule_id":""}`} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/v1/keepalive/trigger", strings.NewReader(body))
		s.Handler().ServeHTTP(rec, req)
		if (rec.Code == 200) != (body == `{"rule_id":""}`) {
			t.Fatal(body, rec.Code)
		}
	}
}
