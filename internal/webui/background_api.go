package webui

import (
	"context"
	"errors"
	"net/http"
	"strings"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

func (s *Server) handleProfilePurpose(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name    string `json:"name"`
		Binding string `json:"binding"`
		Purpose string `json:"purpose"`
	}
	if decodeJSONBody(r, &req) != nil || req.Binding == "" || req.Name == "" || !validPurpose(req.Purpose) {
		writeErrorJSON(w, 400, "invalid_argument", "请指定配置、当前来源和凭据用途", false)
		return
	}
	cfg, _, err := s.opts.Store.Load()
	src, ok := cfg.Profiles[req.Name]
	if err != nil || !ok || src.Credential.Provider == config.ProviderPrompt && req.Purpose != "unknown" {
		writeErrorJSON(w, 400, "config", "此配置无法声明凭据用途", false)
		return
	}
	if err = s.bg.declareBound(req.Name, src, req.Purpose, false, req.Binding); err != nil {
		writeErrorJSON(w, 409, "config", "用途记录不可用或配置已变化，请刷新后核对", false)
		return
	}
	result := map[string]any{"name": req.Name}
	s.profileImpact(req.Name, src.Username, result)
	writeOKJSON(w, 200, result)
}

func (s *Server) profileImpact(name, user string, result map[string]any) {
	s.refreshHistoryAuth()
	if s.keepAlive.refreshAuth() {
		result["reconnect_paused"] = true
	}
	id := accountKey(user)
	if accounts, err := s.historyAccounts(""); err == nil {
		x := accounts[id]
		if x.Policy.Archived {
			result["history_account"] = id
			result["history_sync"] = "archived"
		} else if x.Policy.Auto && x.Policy.Profile == name && x.Policy.Pause != "" {
			result["history_account"] = id
			result["history_sync"] = "paused"
		}
	}
	s.broker.Publish("history_changed", map[string]bool{"profiles": true})
}

func badSource(message string) error {
	return &ipgw.Error{Code: ipgw.CodeConfig, Message: message}
}

type storedLogin struct {
	name    string
	profile config.Profile
	binding string
}

func (s *Server) checkLoginPurpose(opts *app.LoginOptions) (*storedLogin, error) {
	if opts.Credentials != nil || (opts.Method != ipgw.AuthMethodKey && opts.Method != ipgw.AuthMethodPassword) {
		return nil, nil
	}
	cfg, _, err := s.opts.Store.Load()
	if err != nil {
		return nil, badSource("无法读取账号配置")
	}
	p, name, err := app.ResolveConfiguredLoginProfile(cfg, opts.Profile, opts.ExpectedUsername)
	if err != nil {
		switch {
		case errors.Is(err, app.ErrLoginUsernameMismatch):
			return nil, badSource("所选配置与指定账号不符，请重新选择")
		case errors.Is(err, app.ErrLoginUsernameMissing):
			return nil, badSource("没有匹配指定账号的配置，请选择其他配置或使用本次输入")
		case errors.Is(err, app.ErrLoginUsernameAmbiguous):
			return nil, badSource("同一账号存在多个配置，请选择具体配置")
		default:
			return nil, badSource("请选择可用的账号配置")
		}
	}
	a, err := s.bg.snapshot(name, p)
	if err != nil {
		return nil, badSource("用途记录不可用，请改用本次输入或扫码")
	}
	if a.Purpose == "key" && opts.Method != ipgw.AuthMethodKey || a.Purpose == "password" && opts.Method != ipgw.AuthMethodPassword {
		return nil, badSource("登录方式与已声明的凭据用途不符，请使用本次输入或更换配置")
	}
	opts.Profile = name
	if opts.ExpectedUsername == "" {
		opts.ExpectedUsername = p.Username
	}
	opts.ExpectedCredential = &p.Credential
	if opts.Method != ipgw.AuthMethodPassword || p.Credential.Provider == config.ProviderPrompt {
		return nil, nil
	}
	return &storedLogin{name, p, a.Binding}, nil
}

type dashboardRequest struct {
	app.DashboardOptions
	automatic bool
}

// Passive page loads never open an interactive provider. Explicit one-time
// input does not change a profile's purpose or authorize background tasks.
func (s *Server) openUIDashboard(ctx context.Context, req dashboardRequest) (app.DashboardSession, error) {
	opts := req.DashboardOptions
	if opts.Credentials != nil {
		if req.automatic {
			return nil, badSource("自动查询不接受手动输入")
		}
		return s.opts.Gateway.OpenDashboard(ctx, opts)
	}
	cfg, _, err := s.opts.Store.Load()
	if err != nil {
		return nil, badSource("无法读取配置")
	}
	src, name, err := cfg.Profile(strings.TrimSpace(opts.Profile))
	if err != nil {
		return nil, badSource("请选择可用的账号配置")
	}
	if opts.ExpectedUsername != "" && opts.ExpectedUsername != src.Username {
		return nil, badSource("账号配置已变更，请刷新重试")
	}
	a, err := s.bg.snapshot(name, src)
	if err != nil {
		return nil, badSource("用途记录不可用，请改用本次输入或扫码")
	}
	if a.Purpose == "key" {
		return nil, badSource("IPGW Key 不能用于自助服务，请本次输入统一身份认证密码（CAS）或扫码")
	}
	opts.Profile = name
	opts.ExpectedUsername = src.Username
	opts.ExpectedCredential = &src.Credential
	if opts.BindIP == "" {
		opts.BindIP = src.Network.BindIP
	}
	if req.automatic {
		if a.Purpose != "password" || a.Rejected > 0 || src.Credential.Provider == config.ProviderPrompt ||
			src.Credential.Provider == config.ProviderKeyring && !s.bg.desktopKeyring {
			return nil, badSource("请点击查询并确认凭据")
		}
		release, e := s.bg.acquire(ctx, name, src, false)
		if e != nil {
			return nil, badSource("后台查询暂不可用")
		}
		defer release()
		check := func() error {
			current, _, err := s.opts.Store.Load()
			if err != nil || sourceBinding(name, current.Profiles[name]) != sourceBinding(name, src) {
				return errAuthorizationChanged
			}
			now, err := s.bg.snapshot(name, src)
			if err != nil || now != a {
				return errAuthorizationChanged
			}
			return ctx.Err()
		}
		if check() != nil {
			return nil, badSource("配置或凭据状态已变化，请点击查询")
		}
		opts.Credentials = s.bg.credentials(name, src, check)
	}
	dash, err := s.opts.Gateway.OpenDashboard(ctx, opts)
	s.bg.recordFailure(name, src, err, a.Binding)
	return dash, err
}
