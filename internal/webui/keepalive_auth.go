package webui

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
	"github.com/UnbalancedCat/ipgw-meta/internal/switchguard"
)

// ruleConsent belongs to the local background policy, never the portable
// rule, its snapshot, or a configuration backup.
type ruleConsent struct {
	Binding  string `json:"binding,omitempty"`
	Pause    string `json:"pause,omitempty"`
	Rejected uint64 `json:"rejected,omitempty"`
	WakeUsed bool   `json:"wake_used,omitempty"`
}

type ruleIntent uint8

const (
	inspectRule ruleIntent = iota
	saveRule
	restoreRule
	migrateRule
	authorizeRule
	retryRule
	wakeRule
)

type ruleTarget struct {
	name    string
	src     config.Profile
	auth    authSnapshot
	binding string
}

func (m *KeepAliveManager) target(r KeepAliveRule) (ruleTarget, error) {
	if m.store == nil {
		return ruleTarget{}, errAuthorizationChanged
	}
	cfg, found, err := m.store.Load()
	if err != nil || !found {
		return ruleTarget{}, errAuthorizationChanged
	}
	src, name, err := cfg.Profile(r.Profile)
	if err != nil || strings.TrimSpace(src.Username) == "" {
		return ruleTarget{}, errAuthorizationChanged
	}
	t := ruleTarget{name: name, src: src}
	if m.bg == nil {
		return t, nil
	}
	t.auth, err = m.bg.snapshot(name, src)
	if err != nil {
		return ruleTarget{}, errAuthorizationChanged
	}
	// Profile.BindIP is deliberately not used: a rule always has its own
	// explicit IPv4 or a forced default route.
	t.binding = digest("keepalive-v1", r.ID, r.Profile, name, t.auth.Binding, strings.TrimSpace(r.BindIP), fmt.Sprint(r.AutoSwitch))
	return t, nil
}

// Snapshot before taking the policy write lock. A stale proof cannot authorize
// a different profile, even if a default or credential changed during editing.
func (m *KeepAliveManager) ruleAccess(r KeepAliveRule, intent ruleIntent, proof string) (ruleTarget, ruleConsent, error) {
	t, err := m.target(r)
	if m.bg == nil {
		return t, ruleConsent{}, err
	}
	available := err == nil && t.auth.Binding != "" && t.src.Credential.Provider != config.ProviderPrompt && t.auth.Purpose != "key"
	declared := available && t.auth.Purpose == "password"
	if intent == authorizeRule && (!declared || proof == "" || proof != t.auth.Binding) {
		return t, ruleConsent{}, errAuthorizationChanged
	}
	var grant ruleConsent
	err = m.bg.editRules(func(rules map[string]ruleConsent) error {
		previous, exists := rules[r.ID]
		grant = previous
		switch {
		case intent == authorizeRule:
			grant = ruleConsent{Binding: t.binding, Rejected: t.auth.Rejected}
		case !exists && r.Enabled && ((intent == saveRule && declared) || (intent == migrateRule && available)):
			// Only the first local upgrade can keep an existing, untyped rule.
			grant = ruleConsent{Binding: t.binding}
		case !exists && !r.Enabled && intent != restoreRule:
			return nil
		case !available || previous.Binding == "" || previous.Binding != t.binding:
			grant.Pause = "reauthorize"
		case previous.Pause == "reauthorize":
			// A binding which changed and then changed back still needs consent.
		case intent == retryRule && (previous.Pause == "credentials_rejected" || previous.Rejected == t.auth.Rejected):
			// An unreported rejection takes precedence over an unrelated retry.
			grant.Pause = ""
			grant.WakeUsed = false
			grant.Rejected = t.auth.Rejected
		case intent == wakeRule && previous.Pause == "keyring_temporary" && !previous.WakeUsed && m.bg.desktopKeyring:
			grant.Pause = ""
			grant.WakeUsed = true
		}
		if grant.Pause != "reauthorize" && grant.Rejected != t.auth.Rejected {
			grant.Pause = "credentials_rejected"
		}
		rules[r.ID] = grant
		return nil
	})
	if err != nil {
		return t, ruleConsent{}, errAuthorizationChanged
	}
	return t, grant, nil
}

func (m *KeepAliveManager) initAuthorizations() {
	if m.bg == nil {
		return
	}
	saved := m.stateStore.KeepAliveRules()
	m.configMu.Lock()
	defer m.configMu.Unlock()
	for _, item := range m.Snapshot().Rules {
		r := item.Rule
		if !r.Enabled {
			continue
		}
		intent := saveRule
		if len(saved) > 0 {
			intent = inspectRule
			if m.bg.legacy {
				intent = migrateRule
			}
		}
		_, grant, err := m.ruleAccess(r, intent, "")
		if err != nil {
			grant.Pause = "reauthorize"
		}
		if grant.Pause != "" {
			m.mu.Lock()
			m.workers[r.ID].pauseCredential(grant)
			m.mu.Unlock()
		}
	}
}

// refreshAuth is called after local profile edits and shared CAS rejection.
// It never starts a login, transfers a reservation or clears a pause.
func (m *KeepAliveManager) refreshAuth() bool {
	if m.bg == nil {
		return false
	}
	m.configMu.Lock()
	defer m.configMu.Unlock()
	changed := false
	for _, item := range m.Snapshot().Rules {
		if !item.Rule.Enabled {
			continue
		}
		_, grant, err := m.ruleAccess(item.Rule, inspectRule, "")
		if err != nil {
			grant.Pause = "reauthorize"
		}
		if grant.Pause == "" {
			continue
		}
		m.mu.Lock()
		w := m.workers[item.Rule.ID]
		if !w.lockBlocked && w.pauseReason != grant.Pause {
			if w.attemptCancel != nil {
				w.attemptCancel()
			}
			w.pauseCredential(grant)
			changed = true
		}
		m.mu.Unlock()
	}
	if changed {
		m.broker.Publish(EventKeepAlive, m.Snapshot())
	}
	return changed
}

// Persist the retry before publishing a wake. Otherwise refreshAuth can
// restore the old pause while the signal is still queued. configMu protects
// the worker and rule across I/O without holding the snapshot lock.
func (m *KeepAliveManager) resumeCredentialLocked(w *ruleWorker, intent ruleIntent) bool {
	r := w.rule
	m.mu.Unlock()
	_, grant, err := m.ruleAccess(r, intent, "")
	m.mu.Lock()
	if err != nil {
		return false
	}
	if grant.Pause != "" {
		w.pauseCredential(grant)
		return false
	}
	return true
}

func (m *KeepAliveManager) wakeCredentials() {
	if m.bg == nil || !m.bg.desktopKeyring {
		return
	}
	m.configMu.Lock()
	defer m.configMu.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	publish := false
	for _, w := range m.workers {
		if w.active && !w.lockBlocked && w.pauseReason == "keyring_temporary" && w.wakeRetry {
			// The persisted state may already have a stronger pause. In
			// that case there will be no worker event to refresh the UI.
			publish = true
			if !m.resumeCredentialLocked(w, wakeRule) {
				continue
			}
			w.clearFailure()
			w.state = KeepAliveReconnecting
			w.lastMsg = "系统已恢复，正在重新检查钥匙串"
			signalWake(w.wakeCh)
		}
	}
	if publish {
		m.broker.Publish(EventKeepAlive, m.snapshotLocked())
	}
}

func (w *ruleWorker) pauseCredential(grant ruleConsent) {
	w.clearFailure()
	w.state = KeepAlivePausedAuthError
	w.lastCode = string(ipgw.CodeConfig)
	w.failures = 0
	w.username, w.onlineIP = "", ""
	w.pauseReason = grant.Pause
	switch grant.Pause {
	case "keyring_temporary":
		w.lastMsg = "系统钥匙串暂时不可用"
		w.wakeRetry = !grant.WakeUsed
	case "keyring_missing":
		w.lastMsg = "钥匙串中未找到凭据，请检查账号配置"
	case "keyring_denied":
		w.lastMsg = "系统拒绝访问钥匙串，请检查访问权限"
	case "credentials_rejected":
		w.lastCode = string(ipgw.CodeAuthentication)
		w.lastHelpID = ipgw.HelpIDCASCredentials
		w.lastMsg = "统一认证未接受账号或凭据，请核对后单独重试"
	case "credential_unavailable":
		w.lastMsg = "无法在后台使用此凭据，请检查配置或手动登录"
	default:
		w.pauseReason = "reauthorize"
		w.lastMsg = "请核对目标配置与密码用途，重新授权自动重连"
	}
}

func (m *KeepAliveManager) pauseRule(ctx context.Context, w *ruleWorker, grant ruleConsent) time.Duration {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ctx.Err() != nil || w.lockBlocked {
		return 0
	}
	now := time.Now().UTC()
	w.lastChk = &now
	w.pauseCredential(grant)
	m.broker.Publish(EventKeepAlive, m.snapshotLocked())
	m.broker.RecordActivity("keepalive", string(w.state), w.lastCode, w.lastMsg)
	return 0
}

// Only the current binding may persist an outcome. An obsolete worker must
// not replace a new approval or clear another rule's rejection.
func (m *KeepAliveManager) storeOutcome(r KeepAliveRule, grant ruleConsent, reason string) ruleConsent {
	if m.bg == nil {
		return ruleConsent{Pause: reason}
	}
	err := m.bg.editRules(func(rules map[string]ruleConsent) error {
		if rules[r.ID] != grant {
			grant = rules[r.ID]
			if grant.Pause == "" {
				grant.Pause = "reauthorize"
			}
			return nil
		}
		grant.Pause = reason
		if reason == "" {
			grant.WakeUsed = false
		}
		rules[r.ID] = grant
		return nil
	})
	if err != nil {
		grant.Pause = "reauthorize"
	}
	return grant
}

var errOnlineChanged = &ipgw.Error{Code: ipgw.CodeSessionConflict, Message: "online session changed before switching"}

func (m *KeepAliveManager) loginTarget(ctx context.Context, rule KeepAliveRule, opts app.RequestOptions, observed ipgw.Status, t ruleTarget, grant ruleConsent) (ipgw.LoginResult, error) {
	login := app.LoginOptions{
		RequestOptions: opts, ExpectedUsername: t.src.Username,
		Method: ipgw.AuthMethodPassword, SwitchPolicy: app.SwitchForceRefuse,
	}
	if rule.AutoSwitch {
		login.Switch = true
		login.SwitchPolicy = app.SwitchForceLogout
	}
	if m.bg == nil {
		return m.gateway.Login(ctx, login)
	}
	release, err := m.bg.acquire(ctx, t.name, t.src, true)
	if err != nil {
		return ipgw.LoginResult{}, err
	}
	defer release()

	check := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		now, active, err := m.ruleAccess(rule, inspectRule, "")
		if err != nil || now.binding != t.binding {
			return errAuthorizationChanged
		}
		if active.Pause == "credentials_rejected" {
			return errCredentialsRejected
		}
		if active != grant {
			return errAuthorizationChanged
		}
		return ctx.Err()
	}
	if err := check(); err != nil {
		return ipgw.LoginResult{}, err
	}
	switching := observed.Session == ipgw.SessionOnline && observed.Username != t.src.Username && rule.AutoSwitch
	interactive := t.src.Credential.Provider == config.ProviderKeyring && !m.bg.desktopKeyring
	if interactive && switching {
		return ipgw.LoginResult{}, errNoSilentSwitch
	}
	if switching && (observed.Username == "" || !observed.OnlineIP.IsValid()) {
		return ipgw.LoginResult{}, errOnlineChanged
	}

	provider := m.bg.credentials(t.name, t.src, check)
	if interactive {
		provider = m.bg.legacyCredentials(t.name, t.src, check)
	}
	login.Credentials = provider
	if switching {
		// No logout until there is a readable credential. Never ask for it
		// twice or keep a copy across attempts.
		credential, err := provider.Credential(ctx, ipgw.CredentialRequest{Username: t.src.Username, Purpose: ipgw.CredentialPurposeLogin})
		if err != nil {
			return ipgw.LoginResult{}, err
		}
		if credential.Password == "" {
			return ipgw.LoginResult{}, errNoSilentSwitch
		}
		provider.prefetched = &credential
		defer func() { credential = ipgw.Credential{}; provider.prefetched = nil }()
	}
	if err := check(); err != nil {
		return ipgw.LoginResult{}, err
	}
	loginCtx := ctx
	if rule.AutoSwitch {
		// The SDK observes the account again after acquiring its exit lock.
		// If the first probe was offline, it never authorized a logout.
		loginCtx = switchguard.With(ctx, func(_ context.Context, user string, ip netip.Addr) error {
			if !switching || user != observed.Username || ip != observed.OnlineIP {
				return errOnlineChanged
			}
			return check()
		})
	}
	result, err := m.gateway.Login(loginCtx, login)
	if err != nil {
		err = credentialFailure(provider, err)
		m.bg.recordFailure(t.name, t.src, err, t.auth.Binding)
	}
	return result, err
}

var errNoSilentSwitch = errors.New("cannot switch accounts without a silent credential")
