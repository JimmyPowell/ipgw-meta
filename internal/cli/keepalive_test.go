package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
	"github.com/UnbalancedCat/ipgw-meta/internal/keepalive"
)

type foregroundGateway struct {
	recordingGateway
	cancel context.CancelFunc
}

func (g *foregroundGateway) Login(ctx context.Context, opts app.LoginOptions) (ipgw.LoginResult, error) {
	g.loginCalls++
	g.lastLogin = opts
	if g.cancel != nil {
		g.cancel()
		return ipgw.LoginResult{}, ctx.Err()
	}
	return ipgw.LoginResult{}, &ipgw.Error{Code: ipgw.CodeSessionConflict}
}

func TestKeepaliveCLI(t *testing.T) {
	base := t.TempDir()
	for _, key := range []string{"XDG_CONFIG_HOME", "HOME", "AppData"} {
		t.Setenv(key, base)
	}
	store := config.Store{Path: filepath.Join(base, "settings", "config.yaml")}
	cfg := config.Default()
	cfg.DefaultProfile = "campus"
	cfg.Profiles["campus"] = config.Profile{Username: "sample-user", Credential: config.CredentialRef{Provider: config.ProviderEnv, Reference: "LOCAL_SOURCE"}, Switch: config.SwitchLogoutCurrent}
	cfg.Profiles["manual"] = config.Profile{Username: "sample-user", Credential: config.CredentialRef{Provider: config.ProviderPrompt}}
	cfg.Profiles["desktop"] = config.Profile{Username: "sample-user", Credential: config.CredentialRef{Provider: config.ProviderKeyring, Reference: "ref"}}
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	g := &foregroundGateway{}
	var lastLock any
	run := func(ctx context.Context, want int, args ...string) string {
		t.Helper()
		var out, diag bytes.Buffer
		code := Execute(ctx, Options{Mode: ModeMeta, Args: append([]string{"--json", "--config", store.Path, "keepalive", "run"}, args...), NewGateway: func(config.Paths) Gateway { return g }, Out: &out, Err: &diag})
		if code != want {
			t.Fatalf("exit=%d wanted %d", code, want)
		}
		obj := decodeSingleEnvelope(t, out.Bytes())
		if obj["command"] != "keepalive.run" || obj["ok"] != false {
			t.Fatal("unexpected result")
		}
		for _, value := range []string{"sample-user", "LOCAL_SOURCE", "192.0.2.5"} {
			if strings.Contains(out.String()+diag.String(), value) {
				t.Fatal("sensitive output")
			}
		}
		lastLock = obj["error"].(map[string]any)["details"].(map[string]any)["lock_reason"]
		return diag.String()
	}
	for _, args := range [][]string{nil, {"-m", "qr"}, {"-m", "sms"}, {"-m", "password", "--switch"}, {"-m", "key", "--interval", "14"}, {"-m", "key", "--interval", "3601"}, {"--profile", "manual", "-m", "key"}, {"--profile", "desktop", "-m", "password"}} {
		run(t.Context(), 2, args...)
	}
	if lastLock != nil {
		t.Fatal("lock reason on configuration error")
	}
	broken := t.TempDir()
	for _, key := range []string{"XDG_CONFIG_HOME", "HOME", "AppData"} {
		t.Setenv(key, broken)
	}
	dir, err := os.UserConfigDir()
	if err != nil || !strings.HasPrefix(dir, broken) {
		t.Fatal("missing isolated config dir")
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "ipgw-meta-locks"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	run(t.Context(), 2, "--method=key")
	if lastLock != "unavailable" {
		t.Fatal("missing lock directory reason")
	}
	for _, key := range []string{"XDG_CONFIG_HOME", "HOME", "AppData"} {
		t.Setenv(key, base)
	}
	var other keepalive.Group
	drop, err := other.Acquire("192.0.2.5")
	if err != nil {
		t.Fatal(err)
	}
	defer drop()
	if diag := run(t.Context(), 2, "--method=key"); !strings.Contains(diag, "其他进程") {
		t.Fatal("no busy hint")
	}
	if lastLock != "busy" {
		t.Fatal("missing busy reason")
	}
	if g.totalCalls() != 0 {
		t.Fatal("unexpected gateway request")
	}
	drop()
	run(t.Context(), 5, "--interval=15", "--bind-ip", "192.0.2.5", "--method=key")
	if g.lastLogin.SwitchPolicy != app.SwitchForceRefuse || g.lastLogin.BindIP != "192.0.2.5" || g.loginCalls != 1 {
		t.Fatal("invalid foreground login")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	g.cancel = cancel
	run(ctx, 130, "-m", "password")
	if g.logoutCalls != 0 || g.statusCalls != 0 || g.loginCalls != 2 {
		t.Fatal("extra requests")
	}
}

func TestUserUnit(t *testing.T) {
	unit, err := userUnit("/opt/app dir/ipgw-meta", "percent%/with $space/conf", "campus", "", keepaliveOptions{method: ipgw.AuthMethodKey, interval: 60})
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{`ExecStart="/opt/app dir/ipgw-meta"`, "percent%%", "$$space", "SuccessExitStatus=130", "Restart=no", `"--method" "key"`} {
		if !strings.Contains(unit, v) {
			t.Fatal("missing unit field", v)
		}
	}
	if _, err = userUnit("bad\npath", "config", "campus", "", keepaliveOptions{}); err == nil {
		t.Fatal("unsafe unit")
	}
}

func TestKeepAliveBusinessHints(t *testing.T) {
	for id, hint := range map[string]string{ipgw.HelpIDArrearage: "充值", ipgw.HelpIDReconnect: "重连", ipgw.HelpIDDeviceLimit: "设备", ipgw.HelpIDCASCredentials: "统一认证", "UNKNOWN": "官方门户"} {
		var out, diag bytes.Buffer
		r := renderer{mode: outputHuman, out: &out, err: &diag}
		e := &ipgw.Error{Code: ipgw.CodeAuthentication, Details: ipgw.ErrorDetails{HelpID: id}}
		if r.failure("keepalive.run", e) != 4 || !strings.Contains(diag.String(), hint) || !strings.Contains(diag.String(), "重新启动") || strings.Contains(diag.String(), "UNKNOWN") {
			t.Fatal("missing hint", id)
		}
		r.mode = outputJSON
		r.failure("keepalive.run", e)
		if strings.Contains(out.String(), id) != (id != "UNKNOWN") {
			t.Fatal("wrong JSON help ID", id)
		}
	}
}
