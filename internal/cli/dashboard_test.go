package cli

import (
	"bytes"
	"context"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

type recordingDashboardSession struct {
	sessions       []ipgw.OnlineSession
	summary        ipgw.AccountSummary
	usage          []ipgw.UsageRecord
	bills          []ipgw.BillRecord
	recharges      []ipgw.RechargeRecord
	kickResult     ipgw.SessionKickResult
	listErr        error
	summaryErr     error
	kickErr        error
	listCalls      int
	summaryCalls   int
	usageCalls     int
	billsCalls     int
	rechargesCalls int
	kickCalls      int
	kickAllCalls   int
	closeCalls     int
	lastKickIDs    []string
	lastPage       int
}

func (s *recordingDashboardSession) ListSessions(context.Context) ([]ipgw.OnlineSession, error) {
	s.listCalls++
	if s.listErr != nil {
		return nil, s.listErr
	}
	return append([]ipgw.OnlineSession(nil), s.sessions...), nil
}

func (s *recordingDashboardSession) AccountSummary(context.Context) (ipgw.AccountSummary, error) {
	s.summaryCalls++
	if s.summaryErr != nil {
		return ipgw.AccountSummary{}, s.summaryErr
	}
	return s.summary, nil
}

func (s *recordingDashboardSession) KickSessions(_ context.Context, ids []string) (ipgw.SessionKickResult, error) {
	s.kickCalls++
	s.lastKickIDs = append([]string(nil), ids...)
	return s.kickResult, s.kickErr
}

func (s *recordingDashboardSession) KickAllSessions(context.Context) (ipgw.SessionKickResult, error) {
	s.kickAllCalls++
	return s.kickResult, s.kickErr
}

func (*recordingDashboardSession) ListDailyTraffic(context.Context) ([]ipgw.DailyTraffic, error) {
	panic("ordinary CLI queries must not request daily statistics")
}

func (s *recordingDashboardSession) ListUsageHistory(_ context.Context, req ipgw.PageRequest) ([]ipgw.UsageRecord, error) {
	s.usageCalls++
	s.lastPage = req.Page
	return append([]ipgw.UsageRecord(nil), s.usage...), nil
}

func (s *recordingDashboardSession) ListBills(_ context.Context, req ipgw.PageRequest) ([]ipgw.BillRecord, error) {
	s.billsCalls++
	s.lastPage = req.Page
	return append([]ipgw.BillRecord(nil), s.bills...), nil
}

func (s *recordingDashboardSession) ListRecharges(_ context.Context, req ipgw.PageRequest) ([]ipgw.RechargeRecord, error) {
	s.rechargesCalls++
	s.lastPage = req.Page
	return append([]ipgw.RechargeRecord(nil), s.recharges...), nil
}

func (s *recordingDashboardSession) Close() error {
	s.closeCalls++
	return nil
}

func syntheticAccountSummary() ipgw.AccountSummary {
	return ipgw.AccountSummary{
		Identity: ipgw.AccountIdentity{Username: "20250001", Name: "Alice"},
		Package: ipgw.PackageSummary{
			UsedTrafficBytes:    12340000000,
			UsedDurationSeconds: 7265,
			PackageCost:         &ipgw.Money{Currency: "CNY", MinorUnits: 2000},
			Balance:             &ipgw.Money{Currency: "CNY", MinorUnits: 4567},
			Overdue:             false,
		},
		OnlineSessionCount: 2,
		ObservedAt:         time.Date(2026, 8, 27, 4, 0, 0, 0, time.UTC),
	}
}

func syntheticOnlineSessions() []ipgw.OnlineSession {
	return []ipgw.OnlineSession{
		{ID: "1001", IP: netip.MustParseAddr("10.0.0.10"), StartedAt: time.Date(2026, 8, 27, 3, 0, 0, 0, time.UTC), Location: "Hunnan"},
		{ID: "1002", IP: netip.MustParseAddr("10.0.0.11"), StartedAt: time.Date(2026, 8, 27, 3, 30, 0, 0, time.UTC), Location: "Nanhu"},
	}
}

func TestMetaSessionListAndAccountSummaryJSON(t *testing.T) {
	dash := &recordingDashboardSession{
		sessions: syntheticOnlineSessions(),
		summary:  syntheticAccountSummary(),
	}
	gateway := &recordingGateway{dashboardSession: dash}

	exit, stdout, stderr := executeWithRecordingGateway(context.Background(), ModeMeta, []string{"--json", "session", "list"}, false, gateway)
	if exit != 0 || stderr != "" {
		t.Fatalf("session list exit=%d stderr=%q stdout=%q", exit, stderr, stdout)
	}
	env := decodeSingleEnvelope(t, []byte(stdout))
	if env["command"] != "session.list" || env["ok"] != true {
		t.Fatalf("unexpected envelope: %#v", env)
	}
	data := objectField(t, env, "data")
	sessions, ok := data["sessions"].([]any)
	if !ok || len(sessions) != 2 {
		t.Fatalf("sessions = %#v", data["sessions"])
	}
	if dash.closeCalls != 1 {
		t.Fatalf("dashboard session not closed: %d", dash.closeCalls)
	}

	// Default "account" without subcommand maps to account.summary.
	exit, stdout, stderr = executeWithRecordingGateway(context.Background(), ModeMeta, []string{"--json", "account"}, false, gateway)
	if exit != 0 || stderr != "" {
		t.Fatalf("account exit=%d stderr=%q stdout=%q", exit, stderr, stdout)
	}
	env = decodeSingleEnvelope(t, []byte(stdout))
	if env["command"] != "account.summary" || env["ok"] != true {
		t.Fatalf("unexpected account envelope: %#v", env)
	}
	data = objectField(t, env, "data")
	pkg := objectField(t, data, "package")
	if pkg["used_traffic_bytes"] != float64(12340000000) || pkg["used_duration_seconds"] != float64(7265) {
		t.Fatalf("package = %#v", pkg)
	}

	// v1.2 subcommands: usage, bills, recharges with --page.
	dash.usage = []ipgw.UsageRecord{{
		StartedAt: time.Date(2026, 8, 27, 2, 0, 0, 0, time.UTC),
		EndedAt:   time.Date(2026, 8, 27, 3, 0, 0, 0, time.UTC),
		IP:        netip.MustParseAddr("10.0.0.10"), TrafficBytes: 1000, DurationSeconds: 3600,
	}}
	dash.bills = []ipgw.BillRecord{{ID: "B1", Cost: &ipgw.Money{Currency: "CNY", MinorUnits: 2000}, TrafficBytes: 2000, DurationSeconds: 1800, Date: "2026-08"}}
	dash.recharges = []ipgw.RechargeRecord{{ID: "R1", Amount: &ipgw.Money{Currency: "CNY", MinorUnits: 5000}, PaidAt: time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)}}

	for _, sub := range []string{"usage", "bills", "recharges"} {
		exit, stdout, stderr = executeWithRecordingGateway(context.Background(), ModeMeta, []string{"--json", "account", sub, "--page", "2"}, false, gateway)
		if exit != 0 || stderr != "" {
			t.Fatalf("account %s exit=%d stderr=%q stdout=%q", sub, exit, stderr, stdout)
		}
		env = decodeSingleEnvelope(t, []byte(stdout))
		if env["command"] != "account."+sub || env["ok"] != true {
			t.Fatalf("account %s env = %#v", sub, env)
		}
		if dash.lastPage != 2 {
			t.Fatalf("account %s page = %d, want 2", sub, dash.lastPage)
		}
	}
	exit, _, _ = executeWithRecordingGateway(context.Background(), ModeMeta, []string{"account", "bills", "--page", "0"}, false, gateway)
	if exit != 2 {
		t.Fatalf("invalid page 0 exit = %d, want 2", exit)
	}
}

func TestMetaSessionKickGuardsConfirmationAndPartialFailure(t *testing.T) {
	// 1. Invalid argument combinations fail before touching gateway.
	for _, args := range [][]string{
		{"session", "kick"},
		{"session", "kick", "--all", "1001"},
		{"session", "kick", "not-digits"},
		{"session", "kick", "1001", "1001"},
		{"--json", "session", "kick", "--all"},
		{"session", "kick", "--all"}, // non-TTY without --yes
	} {
		gw := &recordingGateway{}
		exit, _, _ := executeWithRecordingGateway(context.Background(), ModeMeta, args, false, gw)
		if exit != 2 || gw.totalCalls() != 0 {
			t.Fatalf("args=%v -> exit=%d calls=%d, want exit=2 calls=0", args, exit, gw.totalCalls())
		}
	}

	// 2. Non-TTY QR is rejected with interaction_required (exit 7).
	gw := &recordingGateway{}
	exit, stdout, _ := executeWithRecordingGateway(context.Background(), ModeMeta, []string{"--json", "session", "list", "--method", "qr"}, false, gw)
	if exit != 7 || gw.totalCalls() != 0 {
		t.Fatalf("headless QR exit=%d calls=%d, want 7/0", exit, gw.totalCalls())
	}
	if objectField(t, decodeSingleEnvelope(t, []byte(stdout)), "error")["code"] != string(ipgw.CodeInteractionRequired) {
		t.Fatalf("unexpected headless QR error: %s", stdout)
	}

	// 3. TTY --all prompts confirmation and honors cancellation (exit 130) vs confirmation (exit 0).
	for _, tc := range []struct {
		name     string
		answer   string
		wantExit int
		wantKick int
	}{
		{"decline", "n\n", 130, 0},
		{"accept", "y\n", 0, 1},
	} {
		t.Run("tty_"+tc.name, func(t *testing.T) {
			inputPath := filepath.Join(t.TempDir(), "stdin.txt")
			if err := os.WriteFile(inputPath, []byte(tc.answer), 0o600); err != nil {
				t.Fatal(err)
			}
			inputFile, err := os.Open(inputPath)
			if err != nil {
				t.Fatal(err)
			}
			defer inputFile.Close()

			dash := &recordingDashboardSession{
				sessions: syntheticOnlineSessions(),
				kickResult: ipgw.SessionKickResult{
					Items:     []ipgw.SessionKickItem{{SessionID: "1001", Outcome: ipgw.KickOutcomeKicked}},
					Succeeded: 1,
				},
			}
			gw := &recordingGateway{dashboardSession: dash}
			var out, errBuf bytes.Buffer
			exit := Execute(context.Background(), Options{
				Mode:       ModeMeta,
				Args:       []string{"session", "kick", "--all"},
				NewGateway: func(config.Paths) Gateway { return gw },
				Input:      inputFile,
				Out:        &out,
				Err:        &errBuf,
				IsTTY:      true,
			})
			if exit != tc.wantExit || dash.kickAllCalls != tc.wantKick {
				t.Fatalf("exit=%d (want %d), kickAllCalls=%d (want %d), stderr=%q", exit, tc.wantExit, dash.kickAllCalls, tc.wantKick, errBuf.String())
			}
		})
	}

	// 4. Partial failure returns non-zero exit AND sanitized error.details.kick in JSON.
	dash := &recordingDashboardSession{
		kickResult: ipgw.SessionKickResult{
			Items: []ipgw.SessionKickItem{
				{SessionID: "1001", Outcome: ipgw.KickOutcomeKicked},
				{SessionID: "1002", Outcome: ipgw.KickOutcomeFailed, Error: &ipgw.Error{Code: ipgw.CodeAuthentication, Message: wireCanary}},
			},
			Succeeded: 1,
			Failed:    1,
		},
		kickErr: &ipgw.Error{Code: ipgw.CodeAuthentication, Message: wireCanary},
	}
	gw = &recordingGateway{dashboardSession: dash}
	exit, stdout, stderr := executeWithRecordingGateway(context.Background(), ModeMeta, []string{"--json", "session", "kick", "1001", "1002"}, false, gw)
	if exit != 4 || stderr != "" {
		t.Fatalf("partial kick exit=%d stderr=%q", exit, stderr)
	}
	if strings.Contains(stdout, wireCanary) {
		t.Fatalf("canary leaked into kick failure JSON: %s", stdout)
	}
	env := decodeSingleEnvelope(t, []byte(stdout))
	errObj := objectField(t, env, "error")
	details := objectField(t, errObj, "details")
	kick := objectField(t, details, "kick")
	if kick["succeeded"] != float64(1) || kick["failed"] != float64(1) {
		t.Fatalf("kick details = %#v", kick)
	}
}

func TestLegacyInfoAndKickCompatibility(t *testing.T) {
	// 1. Bare "ipgw-legacy info" continues to call Status().
	gw := &recordingGateway{}
	exit, _, _ := executeWithRecordingGateway(context.Background(), ModeLegacy, []string{"info"}, false, gw)
	if exit != 0 || gw.statusCalls != 1 || gw.dashboardCalls != 0 {
		t.Fatalf("bare legacy info: exit=%d status=%d dashboard=%d", exit, gw.statusCalls, gw.dashboardCalls)
	}

	// 2. "ipgw-legacy info -a" reuses one DashboardSession for AccountSummary + ListSessions + logs page 1.
	dash := &recordingDashboardSession{
		summary:   syntheticAccountSummary(),
		sessions:  syntheticOnlineSessions(),
		usage:     []ipgw.UsageRecord{{StartedAt: time.Date(2026, 8, 27, 2, 0, 0, 0, time.UTC), EndedAt: time.Date(2026, 8, 27, 3, 0, 0, 0, time.UTC), IP: netip.MustParseAddr("10.0.0.10"), TrafficBytes: 1000, DurationSeconds: 60}},
		bills:     []ipgw.BillRecord{{ID: "B9", Cost: &ipgw.Money{Currency: "CNY", MinorUnits: 2000}, Date: "2026-08"}},
		recharges: []ipgw.RechargeRecord{{ID: "R9", Amount: &ipgw.Money{Currency: "CNY", MinorUnits: 5000}, PaidAt: time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)}},
	}
	gw = &recordingGateway{dashboardSession: dash}
	exit, stdout, stderr := executeWithRecordingGateway(context.Background(), ModeLegacy, []string{"info", "-a"}, false, gw)
	if exit != 0 || stderr != "" {
		t.Fatalf("legacy info -a exit=%d stderr=%q", exit, stderr)
	}
	if gw.dashboardCalls != 1 || dash.summaryCalls != 1 || dash.listCalls != 1 || dash.usageCalls != 1 || dash.billsCalls != 1 || dash.rechargesCalls != 1 || dash.closeCalls != 1 {
		t.Fatalf("legacy info -a calls: dash=%d summary=%d list=%d usage=%d bills=%d recharges=%d close=%d",
			gw.dashboardCalls, dash.summaryCalls, dash.listCalls, dash.usageCalls, dash.billsCalls, dash.rechargesCalls, dash.closeCalls)
	}
	if !strings.Contains(stdout, "20250001") || !strings.Contains(stdout, "1001") || !strings.Contains(stdout, "#B9") || !strings.Contains(stdout, "#R9") {
		t.Fatalf("legacy info -a stdout missing expected fields: %q", stdout)
	}

	// 3. "ipgw-legacy info -l 2 / -b 3 / -r 4" query paginated logs.
	for _, tc := range []struct {
		args []string
		want int
	}{
		{[]string{"info", "-l", "2"}, 2},
		{[]string{"info", "-b", "3"}, 3},
		{[]string{"info", "-r", "4"}, 4},
	} {
		dash = &recordingDashboardSession{summary: syntheticAccountSummary()}
		gw = &recordingGateway{dashboardSession: dash}
		exit, _, stderr = executeWithRecordingGateway(context.Background(), ModeLegacy, tc.args, false, gw)
		if exit != 0 || stderr != "" || dash.lastPage != tc.want {
			t.Fatalf("legacy %v -> exit=%d page=%d stderr=%q", tc.args, exit, dash.lastPage, stderr)
		}
	}

	// 4. "ipgw-legacy kick -u alice -p SECRET-CANARY 1001" warns on stderr and does not leak secret.
	dash = &recordingDashboardSession{
		kickResult: ipgw.SessionKickResult{
			Items:     []ipgw.SessionKickItem{{SessionID: "1001", Outcome: ipgw.KickOutcomeKicked}},
			Succeeded: 1,
		},
	}
	gw = &recordingGateway{dashboardSession: dash}
	exit, stdout, stderr = executeWithRecordingGateway(context.Background(), ModeLegacy, []string{"kick", "-u", "alice", "-p", "SECRET-CANARY", "1001"}, false, gw)
	if exit != 0 || gw.dashboardCalls != 1 || gw.lastDashboard.ExpectedUsername != "alice" || len(dash.lastKickIDs) != 1 || dash.lastKickIDs[0] != "1001" {
		t.Fatalf("legacy kick exit=%d calls=%d user=%q ids=%v", exit, gw.dashboardCalls, gw.lastDashboard.ExpectedUsername, dash.lastKickIDs)
	}
	if !strings.Contains(stderr, "shell history") {
		t.Fatalf("legacy kick -p missing shell history warning: %q", stderr)
	}
	if strings.Contains(stdout, "SECRET-CANARY") || strings.Contains(stderr, "SECRET-CANARY") {
		t.Fatal("legacy kick leaked password canary")
	}
}

func TestBusinessErrorHelpIDIsAllowlistedAndRendered(t *testing.T) {
	for _, tc := range []struct {
		name   string
		helpID string
		want   string
		exists bool
	}{
		{"arrearage", "SRUN-ARREARAGE-001", "SRUN-ARREARAGE-001", true},
		{"reconnect", "SRUN-RECONNECT-001", "SRUN-RECONNECT-001", true},
		{"device_limit", "SRUN-DEVICE-LIMIT-001", "SRUN-DEVICE-LIMIT-001", true},
		{"unknown_canary", wireCanary, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := &ipgw.Error{
				Code:    ipgw.CodeAuthentication,
				Message: wireCanary,
				Details: ipgw.ErrorDetails{HelpID: tc.helpID},
			}
			var jsonOut bytes.Buffer
			exit := (renderer{mode: outputJSON, out: &jsonOut, err: &bytes.Buffer{}}).failure("login", err)
			if exit != 4 {
				t.Fatalf("exit = %d, want 4", exit)
			}
			if strings.Contains(jsonOut.String(), wireCanary) {
				t.Fatalf("canary leaked in JSON: %s", jsonOut.String())
			}
			details := objectField(t, objectField(t, decodeSingleEnvelope(t, jsonOut.Bytes()), "error"), "details")
			got, exists := details["help_id"]
			if exists != tc.exists || (tc.exists && got != tc.want) {
				t.Fatalf("help_id = (%#v, %v), want (%q, %v)", got, exists, tc.want, tc.exists)
			}

			var humanErr bytes.Buffer
			(renderer{mode: outputHuman, out: &bytes.Buffer{}, err: &humanErr}).failure("login", err)
			if strings.Contains(humanErr.String(), wireCanary) {
				t.Fatalf("canary leaked in human stderr: %s", humanErr.String())
			}
			if tc.exists && !strings.Contains(humanErr.String(), tc.want) {
				t.Fatalf("human stderr missing help_id %q: %s", tc.want, humanErr.String())
			}
		})
	}
}
