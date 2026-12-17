package webui

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

const historyDesktop = "windows_desktop"

var errDesktopHistory = errors.New("desktop authorization required")

func (s *Server) historyExecutor(p policy) bool {
	return p.Scope == "" || p.Scope == historyDesktop && s.bg != nil && s.bg.desktopKeyring
}

// A browser connected to another service with the same history.db may reduce
// what is retained or stop automation, never widen another runtime's grant.
func (s *Server) checkHistoryScope(p policy, r historyRequest) error {
	if s.historyExecutor(p) {
		return nil
	}
	if r.Hours != p.Hours || r.Action != "storage" && r.Auto {
		return errDesktopHistory
	}
	for k, n := range r.Months {
		old, ok := p.Months[k]
		if !ok || old != 0 && (n == 0 || n > old) {
			return errDesktopHistory
		}
	}
	return nil
}

func (p *policy) resetPause() {
	p.Pause, p.PauseReason = "", ""
	p.WakeRetry, p.wakeUsed = false, false
	p.Failures = 0
}

func (p *policy) disableSync() {
	p.Backfill = ""
	p.resetPause()
	p.Auto, p.Next = false, 0
	p.Binding, p.authority, p.Profile, p.Scope = "", "", "", ""
	p.rejected = 0
}

func (p *policy) pauseSync(reason, message string) {
	p.Next = 0
	p.Pause, p.PauseReason = message, reason
	p.WakeRetry = p.Scope == historyDesktop && reason == "keyring_temporary" && !p.wakeUsed
}

func (s *Server) authorizeHistory(x historyAccount, p *policy, r historyRequest, now time.Time) error {
	if !r.Consent || len(r.Months) == 0 {
		return errParams
	}
	cfg, _, err := s.opts.Store.Load()
	if err != nil {
		return err
	}
	src, ok := cfg.Profiles[r.Profile]
	if !ok || src.Username != x.User {
		return errParams
	}
	scope := ""
	switch src.Credential.Provider {
	case config.ProviderKeyring:
		if s.bg == nil || !s.bg.desktopKeyring {
			return errDesktopHistory
		}
		scope = historyDesktop
	case config.ProviderFile, config.ProviderEnv:
	default:
		return errParams
	}
	snap, err := s.bg.snapshot(r.Profile, src)
	if err != nil {
		return err
	}
	if r.Binding != "" && r.Binding != snap.Binding {
		return errHistoryChanged
	}
	// Older env/file clients only sent consent. A new client sends the
	// confirmed binding and must declare password use before first opt-in.
	continueLegacy := p.Auto && p.Profile == r.Profile && p.Pause == "" && scope == ""
	if snap.Purpose == "key" || scope != "" && r.Binding == "" ||
		r.Binding != "" && snap.Purpose != "password" && !continueLegacy {
		return errParams
	}
	b := sourceBinding(r.Profile, src)
	if !p.Auto || b != p.Binding || p.authority != snap.Binding || p.Pause != "" || p.rejected != snap.Rejected {
		p.Next = now.Unix()
		p.Daily, p.OfficialAt = 0, 0
	} else if _, had := p.Months["daily"]; !had {
		if _, want := r.Months["daily"]; want {
			p.Next = now.Unix()
			p.OfficialAt = 0
		}
	}
	p.Profile, p.Scope, p.Binding = r.Profile, scope, b
	p.authority, p.rejected = snap.Binding, snap.Rejected
	p.Auto = true
	p.resetPause()
	return nil
}

// Source binding covers routing as well as the credential reference. The
// second binding covers declared purpose and credential replacement generation.
// Old env/file policies have only the former and can be adopted without a read
// from the credential store.
func (s *Server) historyAuthority(p policy, src config.Profile) (string, error) {
	if p.Binding == "" || p.Binding != sourceBinding(p.Profile, src) || p.User != src.Username {
		return "", errAuthorizationChanged
	}
	switch src.Credential.Provider {
	case config.ProviderEnv, config.ProviderFile:
		if p.Scope != "" {
			return "", errAuthorizationChanged
		}
	case config.ProviderKeyring:
		if p.Scope != historyDesktop || p.authority == "" {
			return "", errAuthorizationChanged
		}
	default:
		return "", errAuthorizationChanged
	}
	snap, err := s.bg.snapshot(p.Profile, src)
	if err != nil {
		return "", err
	}
	if snap.Purpose == "key" || p.Scope == historyDesktop && snap.Purpose != "password" ||
		p.authority != "" && snap.Binding != p.authority {
		return "", errAuthorizationChanged
	}
	if p.rejected != snap.Rejected {
		return snap.Binding, errCredentialsRejected
	}
	return snap.Binding, nil
}

func (s *Server) refreshHistoryAuth() {
	s.reconcileHistory()
}

// A system resume is the only automatic way out of a temporary keyring pause.
// Consume the retry before scheduling, including when a manual task owns the
// account. Restarting the application does not replenish it.
func (s *Server) wakeHistory() {
	if s.bg == nil || !s.bg.desktopKeyring {
		return
	}
	s.reconcileHistory()
	list, err := s.historyAccounts("")
	if err != nil {
		return
	}
	for id, x := range list {
		if !x.Policy.WakeRetry || x.Policy.Scope != historyDesktop {
			continue
		}
		if err := s.historyTx(true, func(tx *sql.Tx) error {
			p, err := getPolicy(tx, id)
			if err != nil {
				return err
			}
			if !p.Auto || p.Archived || p.Revision != x.Policy.Revision || !p.WakeRetry ||
				p.wakeUsed || p.PauseReason != "keyring_temporary" || p.Scope != historyDesktop {
				return errHistoryChanged
			}
			p.WakeRetry, p.wakeUsed = false, true
			p.Pause, p.PauseReason = "", ""
			p.Next = time.Now().Unix()
			p.DataRevision = p.recordsRevision()
			p.Revision = rand.Text()
			return savePolicy(tx, id, p)
		}); err == nil {
			s.broker.Publish("history_changed", map[string]bool{"schedule": true})
			s.kickHistory(id)
		}
	}
}

// Only the automatic login phase is serialized. Manual operations retain
// their interactive providers and do not wait for the background queue.
func (s *Server) automaticDashboard(ctx context.Context, x historyAccount, req historyRequest, src config.Profile, check func() error) (app.DashboardSession, error) {
	release, err := s.bg.acquire(ctx, req.Profile, src, false)
	if err != nil {
		return nil, err
	}
	defer release()
	if err := check(); err != nil {
		return nil, err
	}
	opts := app.DashboardOptions{
		RequestOptions:   app.RequestOptions{Profile: req.Profile, BindIP: src.Network.BindIP},
		ExpectedUsername: x.User, Method: ipgw.AuthMethodPassword,
		Credentials: s.bg.credentials(req.Profile, src, check),
	}
	dash, err := s.opts.Gateway.OpenDashboard(ctx, opts)
	err = credentialFailure(opts.Credentials, err)
	s.bg.recordFailure(req.Profile, src, err, x.Policy.authority)
	return dash, err
}

func historyAuthFailure(err error) (reason, message string) {
	reason = credentialReason(err)
	switch reason {
	case "keyring_temporary":
		message = "系统凭据暂时不可用，请稍后重试"
	case "keyring_missing":
		message = "找不到系统凭据，请编辑配置"
	case "keyring_denied":
		message = "系统拒绝访问凭据，请检查权限"
	case "credential_unavailable":
		message = "无法读取同步凭据，请检查配置"
	case "authorization_changed":
		reason, message = "reauthorize", "同步来源已变化，请重新授权"
	case "credentials_rejected":
		message = "统一认证拒绝，请检查账号和密码"
	}
	return reason, message
}
