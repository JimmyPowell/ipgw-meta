package webui

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
	"github.com/UnbalancedCat/ipgw-meta/internal/keepalive"
)

type KeepAliveState string

const (
	KeepAliveStopped           KeepAliveState = "stopped"
	KeepAliveOnline            KeepAliveState = "online"
	KeepAliveReconnecting      KeepAliveState = "reconnecting"
	KeepAlivePausedConflict    KeepAliveState = "paused_conflict"
	KeepAlivePausedAuthError   KeepAliveState = "paused_auth_error"
	KeepAlivePausedInteraction KeepAliveState = "paused_interaction"
	KeepAliveError             KeepAliveState = "error"
)

const (
	defaultKeepAliveInterval   = 60
	minKeepAliveInterval       = 15
	maxKeepAliveInterval       = 3600
	defaultKeepAliveMaxBackoff = 300
)

var errKeepAlivePersistence = errors.New("failed to save keep-alive rules")

// KeepAliveConfig is preserved for CLI flag initialization and legacy API callers.
type KeepAliveConfig struct {
	Enabled           bool   `json:"enabled"`
	Profile           string `json:"profile,omitempty"`
	BindIP            string `json:"bind_ip,omitempty"`
	IntervalSeconds   int    `json:"interval_seconds"`
	MaxBackoffSeconds int    `json:"max_backoff_seconds"`
	AutoSwitch        bool   `json:"auto_switch"`
}

func DefaultKeepAliveConfig() KeepAliveConfig {
	return KeepAliveConfig{
		Enabled:           false,
		IntervalSeconds:   defaultKeepAliveInterval,
		MaxBackoffSeconds: defaultKeepAliveMaxBackoff,
		AutoSwitch:        false,
	}
}

// KeepAliveRule defines one independent keep-alive target bound to a specific
// NIC (BindIP, or default route when empty) and a Profile (multiple NICs may
// share the same Profile or use different Profiles).
type KeepAliveRule struct {
	ID                string `json:"id"`
	Name              string `json:"name,omitempty"`
	Enabled           bool   `json:"enabled"`
	Profile           string `json:"profile,omitempty"`
	BindIP            string `json:"bind_ip,omitempty"`
	IntervalSeconds   int    `json:"interval_seconds"`
	MaxBackoffSeconds int    `json:"max_backoff_seconds"`
	AutoSwitch        bool   `json:"auto_switch"`
}

func (r KeepAliveRule) normalized() KeepAliveRule {
	r.ID = strings.TrimSpace(r.ID)
	r.Name = strings.TrimSpace(r.Name)
	r.Profile = strings.TrimSpace(r.Profile)
	r.BindIP = strings.TrimSpace(r.BindIP)
	if r.IntervalSeconds < minKeepAliveInterval {
		r.IntervalSeconds = minKeepAliveInterval
	}
	if r.IntervalSeconds > maxKeepAliveInterval {
		r.IntervalSeconds = maxKeepAliveInterval
	}
	if r.MaxBackoffSeconds < r.IntervalSeconds {
		r.MaxBackoffSeconds = r.IntervalSeconds
	}
	if r.MaxBackoffSeconds > maxKeepAliveInterval {
		r.MaxBackoffSeconds = maxKeepAliveInterval
	}
	return r
}

func (r KeepAliveRule) Validate() error {
	if r.BindIP != "" {
		ip, err := netip.ParseAddr(r.BindIP)
		if err != nil || !ip.Is4() || ip.IsUnspecified() || ip.IsMulticast() {
			return errors.New("bind_ip must be a valid IPv4 address")
		}
	}
	return nil
}

type KeepAliveRuleStatus struct {
	Rule                KeepAliveRule  `json:"rule"`
	State               KeepAliveState `json:"state"`
	Username            string         `json:"username,omitempty"`
	OnlineIP            string         `json:"online_ip,omitempty"`
	LastCheckAt         *time.Time     `json:"last_check_at,omitempty"`
	NextCheckAt         *time.Time     `json:"next_check_at,omitempty"`
	PauseReason         string         `json:"pause_reason,omitempty"`
	WakeRetry           bool           `json:"wake_retry,omitempty"`
	LastHelpID          string         `json:"last_help_id,omitempty"`
	LockReason          string         `json:"lock_reason,omitempty"`
	ConflictRuleID      string         `json:"conflict_rule_id,omitempty"`
	LastErrorCode       string         `json:"last_error_code,omitempty"`
	LastMessage         string         `json:"last_message,omitempty"`
	ConsecutiveFailures int            `json:"consecutive_failures"`
}

type KeepAliveSnapshot struct {
	// Aggregate fields for quick overview / tray sync
	EnabledCount int                   `json:"enabled_count"`
	OnlineCount  int                   `json:"online_count"`
	AlertCount   int                   `json:"alert_count"`
	State        KeepAliveState        `json:"state"`
	LastMessage  string                `json:"last_message,omitempty"`
	Rules        []KeepAliveRuleStatus `json:"rules"`

	// Backwards-compatible summary of the primary rule (first rule if present)
	Config KeepAliveConfig `json:"config"`
}

type ruleWorker struct {
	rule                                   KeepAliveRule
	state                                  KeepAliveState
	username                               string
	onlineIP                               string
	lastChk                                *time.Time
	nextChk                                *time.Time
	lastHelpID, lockReason, conflictRuleID string
	lastCode                               string
	lastMsg                                string
	failures                               int

	pauseReason   string
	wakeRetry     bool
	attemptCancel context.CancelFunc
	wakeCh        chan struct{}
	stopCh        chan struct{}
	doneCh        chan struct{}
	cancel        context.CancelFunc
	active        bool
	release       func()
	lockBlocked   bool
}

// KeepAliveManager orchestrates multiple independent per-NIC / per-Profile
// keep-alive workers strictly adhering to PROTO-LOGIN-001.
type KeepAliveManager struct {
	bg         *backgroundAuth
	exits      keepalive.Group
	gateway    Gateway
	store      ProfileStore
	stateStore *StateStore
	broker     *EventBroker

	configMu    sync.Mutex // serializes worker lifecycle and rule configuration changes
	mu          sync.Mutex
	workers     map[string]*ruleWorker
	order       []string
	running     bool
	runCtx      context.Context
	watchCancel context.CancelFunc
	watchDone   chan struct{}
}

func NewKeepAliveManager(gateway Gateway, store ProfileStore, broker *EventBroker, initial KeepAliveConfig, stateStore *StateStore) *KeepAliveManager {
	if stateStore == nil {
		stateStore = NewStateStore("")
	}
	m := &KeepAliveManager{
		gateway:    gateway,
		store:      store,
		stateStore: stateStore,
		broker:     broker,
		workers:    make(map[string]*ruleWorker),
	}

	var saved []KeepAliveRule
	if stateStore != nil {
		saved = stateStore.KeepAliveRules()
	}

	if len(saved) > 0 {
		for _, r := range saved {
			r = r.normalized()
			if r.ID == "" {
				r.ID = newRuleID()
			}
			m.addWorkerLocked(r)
		}
	} else {
		// Seed a default rule so single-NIC users can toggle keep-alive in one click.
		r := KeepAliveRule{
			ID:                "default",
			Name:              "默认网卡",
			Enabled:           initial.Enabled,
			Profile:           initial.Profile,
			BindIP:            initial.BindIP,
			IntervalSeconds:   initial.IntervalSeconds,
			MaxBackoffSeconds: initial.MaxBackoffSeconds,
			AutoSwitch:        initial.AutoSwitch,
		}.normalized()
		m.addWorkerLocked(r)
	}
	return m
}

func newRuleID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "ka-" + hex.EncodeToString(b)
}

func (m *KeepAliveManager) addWorkerLocked(r KeepAliveRule) *ruleWorker {
	w := &ruleWorker{
		rule:   r,
		state:  KeepAliveStopped,
		wakeCh: make(chan struct{}, 1),
	}
	if r.Enabled {
		w.state = KeepAliveReconnecting
	}
	m.workers[r.ID] = w
	m.order = append(m.order, r.ID)
	return w
}

func (m *KeepAliveManager) Start(ctx context.Context) {
	m.configMu.Lock()
	defer m.configMu.Unlock()
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return
	}
	m.running = true
	m.runCtx = ctx
	for _, id := range m.order {
		w := m.workers[id]
		if w != nil && w.rule.Enabled {
			m.startWorkerLocked(w)
		}
	}
	watchCtx, watchCancel := context.WithCancel(ctx)
	watchDone := make(chan struct{})
	m.watchCancel = watchCancel
	m.watchDone = watchDone
	m.mu.Unlock()

	watcher := NewNetworkWatcher(m.handleNetworkChanged)
	go func() {
		defer close(watchDone)
		watcher.Run(watchCtx)
	}()
}

func (m *KeepAliveManager) Stop() {
	m.configMu.Lock()
	defer m.configMu.Unlock()
	m.mu.Lock()
	if !m.running {
		m.mu.Unlock()
		return
	}
	m.running = false
	watchCancel := m.watchCancel
	watchDone := m.watchDone
	m.watchCancel = nil
	m.watchDone = nil
	var waitList []chan struct{}
	for _, w := range m.workers {
		if done := m.stopWorkerLocked(w); done != nil {
			waitList = append(waitList, done)
		}
	}
	m.mu.Unlock()

	if watchCancel != nil {
		watchCancel()
	}
	if watchDone != nil {
		<-watchDone
	}
	for _, ch := range waitList {
		<-ch
	}
	m.mu.Lock()
	for _, w := range m.workers {
		// A blocked rule has no reservation to release. Preserve the reason
		// so Start can clear its paused state after reacquiring the lock.
		if w.release != nil {
			w.releaseExit()
		}
	}
	m.mu.Unlock()
}

// NotifyNetworkChanged resets consecutive failure backoff on all enabled rules
// except credentials that need explicit recovery or a desktop wake. It
// wakes their workers so Wi-Fi/Ethernet recovery does not wait out a 5-minute backoff.
func (m *KeepAliveManager) NotifyNetworkChanged() KeepAliveSnapshot {
	m.mu.Lock()
	for _, id := range m.order {
		w := m.workers[id]
		if w != nil && w.rule.Enabled && !w.lockBlocked && w.pauseReason == "" {
			w.failures = 0
			w.clearFailure()
			if w.state != KeepAliveOnline {
				w.state = KeepAliveReconnecting
				w.lastMsg = "检测到网络变化，正在检查并重连"
			}
			signalWake(w.wakeCh)
		}
	}
	snap := m.snapshotLocked()
	if m.broker != nil {
		m.broker.Publish(EventKeepAlive, snap)
	}
	m.mu.Unlock()
	return snap
}

func (m *KeepAliveManager) handleNetworkChanged(ctx context.Context) {
	if m.gateway != nil && m.broker != nil {
		if !HasActiveLocalIPv4() {
			m.broker.Publish(EventStatus, StatusPayload{
				Status: ipgw.Status{
					Network:    ipgw.NetworkUnreachable,
					Session:    ipgw.SessionUnknown,
					ObservedAt: time.Now().UTC(),
				},
				LocalNetwork: LocalNetworkNone,
			})
		} else {
			probeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			st, err := m.gateway.Status(probeCtx, app.RequestOptions{})
			cancel()
			if err == nil {
				m.broker.Publish(EventStatus, StatusPayload{
					Status:       st,
					LocalNetwork: LocalNetworkAvailable,
				})
			} else {
				m.broker.Publish(EventStatus, StatusPayload{
					Status: ipgw.Status{
						Network:    ipgw.NetworkUnreachable,
						Session:    ipgw.SessionUnknown,
						ObservedAt: time.Now().UTC(),
					},
					LocalNetwork: LocalNetworkState(),
				})
			}
		}
	}
	if m.Snapshot().EnabledCount > 0 {
		m.NotifyNetworkChanged()
	}
}

func (w *ruleWorker) clearFailure() {
	w.pauseReason, w.wakeRetry = "", false
	w.lastCode, w.lastHelpID, w.lockReason, w.conflictRuleID = "", "", "", ""
	w.nextChk = nil
}

func (m *KeepAliveManager) blockLocked(w *ruleWorker, reason, id, msg string) {
	changed := !w.lockBlocked || w.lockReason != reason || w.conflictRuleID != id
	w.clearFailure()
	w.lockBlocked = true
	w.lockReason, w.conflictRuleID = reason, id
	w.state, w.lastCode, w.lastMsg = KeepAlivePausedConflict, string(ipgw.CodeConfig), msg
	if changed && m.broker != nil {
		m.broker.RecordActivity("keepalive", string(w.state), w.lastCode, msg)
	}
}

// Reservations stay with a paused rule. Never hand them to a waiting rule
// on release: rechecking the latter may sign in a different account.
func (m *KeepAliveManager) startWorkerLocked(w *ruleWorker) {
	if !m.running || w.active {
		return
	}
	if w.release == nil {
		for _, id := range m.order {
			other := m.workers[id]
			if other != nil && other != w && other.release != nil && other.rule.BindIP == w.rule.BindIP {
				m.blockLocked(w, "duplicate_rule", id, "已有规则占用相同出口")
				return
			}
		}
		release, err := m.exits.Acquire(w.rule.BindIP)
		if err != nil {
			if errors.Is(err, keepalive.ErrBusy) {
				m.blockLocked(w, "busy", "", "其他进程正在保活，请先停止该任务再手动重试")
			} else {
				m.blockLocked(w, "unavailable", "", "无法取得保活锁，请检查本机目录权限和文件锁支持")
			}
			return
		}
		w.release = release
		if w.lockBlocked {
			w.lockBlocked = false
			w.state = KeepAliveReconnecting
			w.clearFailure()
			w.lastMsg = "重新取得保活锁"
		}
	}
	w.active = true
	w.wakeCh = make(chan struct{}, 1)
	w.stopCh = make(chan struct{})
	w.doneCh = make(chan struct{})
	ctx, cancel := context.WithCancel(m.runCtx)
	w.cancel = cancel
	go m.workerLoop(ctx, w, w.stopCh, w.doneCh)
}

// Keep the reservation across an in-flight cancellation and a tentative
// persistence operation. A failed edit can restart the old worker safely.
func (w *ruleWorker) releaseExit() {
	if w.release != nil {
		w.release()
		w.release = nil
	}
	w.lockBlocked = false
}

func (m *KeepAliveManager) stopWorkerLocked(w *ruleWorker) chan struct{} {
	if !w.active {
		return nil
	}
	w.cancel()
	close(w.stopCh)
	w.active = false
	return w.doneCh
}

func (m *KeepAliveManager) Snapshot() KeepAliveSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.snapshotLocked()
}

func (m *KeepAliveManager) snapshotLocked() KeepAliveSnapshot {
	snap := KeepAliveSnapshot{
		Rules:  make([]KeepAliveRuleStatus, 0, len(m.order)),
		State:  KeepAliveStopped,
		Config: DefaultKeepAliveConfig(),
	}
	for _, id := range m.order {
		w, ok := m.workers[id]
		if !ok {
			continue
		}
		rs := KeepAliveRuleStatus{
			Rule:          w.rule,
			State:         w.state,
			Username:      w.username,
			OnlineIP:      w.onlineIP,
			LastErrorCode: w.lastCode,
			PauseReason:   w.pauseReason, WakeRetry: w.wakeRetry,
			LastHelpID: w.lastHelpID, LockReason: w.lockReason, ConflictRuleID: w.conflictRuleID,
			LastMessage:         w.lastMsg,
			ConsecutiveFailures: w.failures,
		}
		if rs.ConflictRuleID != "" {
			owner := m.workers[rs.ConflictRuleID]
			if owner == nil || owner.release == nil || owner.rule.BindIP != w.rule.BindIP {
				rs.ConflictRuleID = ""
				rs.LastMessage = "原占用规则已释放出口，请手动重试"
			}
		}
		if w.lastChk != nil {
			t := *w.lastChk
			rs.LastCheckAt = &t
		}
		if w.nextChk != nil {
			t := *w.nextChk
			rs.NextCheckAt = &t
		}
		snap.Rules = append(snap.Rules, rs)

		if w.rule.Enabled {
			snap.EnabledCount++
			if w.state == KeepAliveOnline {
				snap.OnlineCount++
			}
			if isPausedState(w.state) {
				snap.AlertCount++
			}
		}
	}

	// Aggregate overall state for tray & quick status badge
	switch {
	case snap.EnabledCount == 0:
		snap.State = KeepAliveStopped
		snap.LastMessage = "保活已关闭"
	case snap.AlertCount > 0:
		snap.State = KeepAlivePausedConflict
		snap.LastMessage = "部分网卡保活已暂停，请检查状态"
	case snap.OnlineCount == snap.EnabledCount:
		snap.State = KeepAliveOnline
		snap.LastMessage = "全部已启用网卡均在线"
	default:
		snap.State = KeepAliveReconnecting
		snap.LastMessage = "正在探测或重连中"
	}

	if len(snap.Rules) > 0 {
		first := snap.Rules[0].Rule
		snap.Config = KeepAliveConfig{
			Enabled:           first.Enabled,
			Profile:           first.Profile,
			BindIP:            first.BindIP,
			IntervalSeconds:   first.IntervalSeconds,
			MaxBackoffSeconds: first.MaxBackoffSeconds,
			AutoSwitch:        first.AutoSwitch,
		}
	}
	return snap
}

func (m *KeepAliveManager) persistSnapshot(snap KeepAliveSnapshot, paused *[]string) error {
	rules := make([]KeepAliveRule, 0, len(snap.Rules))
	for _, status := range snap.Rules {
		rules = append(rules, status.Rule)
	}
	return m.stateStore.setKeepAliveRules(rules, paused)
}

// UpsertRule creates or updates a keep-alive rule by ID and persists state.
func (m *KeepAliveManager) UpsertRule(rule KeepAliveRule) (KeepAliveSnapshot, error) {
	return m.saveRule(rule, saveRule, "")
}

func (m *KeepAliveManager) RestoreRule(rule KeepAliveRule) (KeepAliveSnapshot, error) {
	return m.saveRule(rule, restoreRule, "")
}

func (m *KeepAliveManager) saveRule(rule KeepAliveRule, intent ruleIntent, proof string) (KeepAliveSnapshot, error) {
	m.configMu.Lock()
	defer m.configMu.Unlock()
	return m.upsertRule(rule, intent, proof)
}

func (m *KeepAliveManager) upsertRule(rule KeepAliveRule, intent ruleIntent, proof string) (KeepAliveSnapshot, error) {
	rule = rule.normalized()
	if err := rule.Validate(); err != nil {
		return KeepAliveSnapshot{}, err
	}
	if rule.ID == "" {
		rule.ID = newRuleID()
	}

	m.mu.Lock()
	w, exists := m.workers[rule.ID]
	var done chan struct{}
	if exists {
		done = m.stopWorkerLocked(w)
	}
	m.mu.Unlock()
	if done != nil {
		<-done
	}

	// Save the candidate configuration before making it visible or starting a worker.
	previous := m.Snapshot()
	snap := m.Snapshot()
	if exists {
		for i := range snap.Rules {
			if snap.Rules[i].Rule.ID == rule.ID {
				snap.Rules[i].Rule = rule
			}
		}
	} else {
		snap.Rules = append(snap.Rules, KeepAliveRuleStatus{Rule: rule})
	}
	err := m.persistSnapshot(snap, nil)
	var grant ruleConsent
	if err == nil && m.bg != nil {
		_, grant, err = m.ruleAccess(rule, intent, proof)
		if !rule.Enabled && intent == saveRule {
			// A local policy storage failure must never prevent turning a
			// rule off. Enabling it rechecks the policy independently.
			err = nil
		}
		if err != nil {
			if failed := m.persistSnapshot(previous, nil); failed != nil {
				err = failed
			}
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil {
		if done != nil {
			m.startWorkerLocked(w)
		}
		if errors.Is(err, errAuthorizationChanged) {
			return KeepAliveSnapshot{}, err
		}
		return KeepAliveSnapshot{}, fmt.Errorf("%w: %w", errKeepAlivePersistence, err)
	}

	if !exists {
		w = m.addWorkerLocked(rule)
	} else {
		if !rule.Enabled || w.rule.BindIP != rule.BindIP {
			w.releaseExit()
		}
		w.rule = rule
		w.username, w.onlineIP, w.lastChk = "", "", nil
		w.failures = 0
		w.clearFailure()
	}
	w.nextChk = nil
	if !rule.Enabled {
		w.clearFailure()
		w.state = KeepAliveStopped
		w.lastMsg = "已关闭"
	} else {
		w.state = KeepAliveReconnecting
		w.lastMsg = "已启用"
		if grant.Pause != "" {
			w.pauseCredential(grant)
		}
		m.startWorkerLocked(w)
	}
	snap = m.snapshotLocked()
	m.broker.Publish(EventKeepAlive, snap)
	return snap, nil
}

// DeleteRule stops and removes a keep-alive rule by ID.
func (m *KeepAliveManager) DeleteRule(id string) (KeepAliveSnapshot, error) {
	m.configMu.Lock()
	defer m.configMu.Unlock()
	id = strings.TrimSpace(id)

	m.mu.Lock()
	w, ok := m.workers[id]
	if !ok {
		m.mu.Unlock()
		return KeepAliveSnapshot{}, errors.New("keep-alive rule not found")
	}
	done := m.stopWorkerLocked(w)
	m.mu.Unlock()
	if done != nil {
		<-done
	}

	snap := m.Snapshot()
	kept := snap.Rules[:0]
	for _, status := range snap.Rules {
		if status.Rule.ID != id {
			kept = append(kept, status)
		}
	}
	snap.Rules = kept
	err := m.persistSnapshot(snap, nil)
	if err == nil && m.bg != nil {
		err = m.bg.editRules(func(rules map[string]ruleConsent) error {
			delete(rules, id)
			return nil
		})
		if err != nil {
			_ = m.persistSnapshot(m.Snapshot(), nil)
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil {
		if done != nil {
			m.startWorkerLocked(w)
		}
		return KeepAliveSnapshot{}, fmt.Errorf("%w: %w", errKeepAlivePersistence, err)
	}

	w.releaseExit()
	delete(m.workers, id)
	nextOrder := make([]string, 0, len(m.order)-1)
	for _, cur := range m.order {
		if cur != id {
			nextOrder = append(nextOrder, cur)
		}
	}
	m.order = nextOrder
	snap = m.snapshotLocked()
	m.broker.Publish(EventKeepAlive, snap)
	return snap, nil
}

// UpdateConfig keeps backwards compatibility with legacy single-config PUT /api/v1/keepalive.
func (m *KeepAliveManager) UpdateConfig(cfg KeepAliveConfig) KeepAliveSnapshot {
	m.configMu.Lock()
	defer m.configMu.Unlock()
	return m.updateConfig(cfg)
}

func (m *KeepAliveManager) updateConfig(cfg KeepAliveConfig) KeepAliveSnapshot {
	m.mu.Lock()
	targetID := "default"
	if len(m.order) > 0 {
		targetID = m.order[0]
	}
	name := "默认网卡"
	if w, ok := m.workers[targetID]; ok && w.rule.Name != "" {
		name = w.rule.Name
	}
	m.mu.Unlock()

	snap, err := m.upsertRule(KeepAliveRule{
		ID:                targetID,
		Name:              name,
		Enabled:           cfg.Enabled,
		Profile:           cfg.Profile,
		BindIP:            cfg.BindIP,
		IntervalSeconds:   cfg.IntervalSeconds,
		MaxBackoffSeconds: cfg.MaxBackoffSeconds,
		AutoSwitch:        cfg.AutoSwitch,
	}, saveRule, "")
	if err != nil {
		return m.Snapshot()
	}
	return snap
}

// SetAllEnabled pauses the enabled group or restores the last paused group.
func (m *KeepAliveManager) SetAllEnabled(enabled bool) KeepAliveSnapshot {
	m.configMu.Lock()
	defer m.configMu.Unlock()

	remembered := m.stateStore.PausedKeepAliveRuleIDs()
	m.mu.Lock()
	if len(m.order) == 0 {
		m.mu.Unlock()
		if enabled {
			return m.updateConfig(KeepAliveConfig{Enabled: true, IntervalSeconds: defaultKeepAliveInterval})
		}
		return m.Snapshot()
	}

	if enabled {
		alreadyEnabled := false
		for _, id := range m.order {
			if w := m.workers[id]; w != nil && w.rule.Enabled {
				alreadyEnabled = true
				break
			}
		}
		if alreadyEnabled {
			snap := m.snapshotLocked()
			m.mu.Unlock()
			return snap
		}
	}

	restore := make(map[string]bool)
	if enabled && len(m.order) > 1 {
		for _, id := range remembered {
			if m.workers[id] != nil {
				restore[id] = true
			}
		}
	}
	var paused []string
	candidate := m.snapshotLocked()
	for i := range candidate.Rules {
		r := &candidate.Rules[i].Rule
		if len(m.order) > 1 && !enabled && r.Enabled {
			paused = append(paused, r.ID)
		}
		r.Enabled = enabled && (len(restore) == 0 || restore[r.ID])
	}
	var memory *[]string
	if enabled || len(m.order) == 1 || len(paused) > 0 {
		memory = &paused
	}
	m.mu.Unlock()
	// Do not relinquish an active reservation, or start a new login, until
	// the whole group change (including pause memory) is durable.
	if err := m.persistSnapshot(candidate, memory); err != nil {
		return m.Snapshot()
	}
	if m.bg != nil {
		for i, item := range candidate.Rules {
			if !item.Rule.Enabled {
				continue
			}
			_, grant, err := m.ruleAccess(item.Rule, saveRule, "")
			if err != nil {
				grant.Pause = "reauthorize"
			}
			candidate.Rules[i].PauseReason = grant.Pause
			candidate.Rules[i].WakeRetry = grant.Pause == "keyring_temporary" && !grant.WakeUsed
		}
	}
	m.mu.Lock()
	var stopped []chan struct{}
	for _, item := range candidate.Rules {
		w := m.workers[item.Rule.ID]
		want := item.Rule.Enabled
		if want && !w.rule.Enabled {
			w.failures = 0
			w.clearFailure()
			w.state = KeepAliveReconnecting
			w.lastMsg = "已启用"
		}
		w.rule.Enabled = want
		if want {
			if item.PauseReason != "" {
				w.pauseCredential(ruleConsent{Pause: item.PauseReason, WakeUsed: !item.WakeRetry})
			}
			m.startWorkerLocked(w)
		} else {
			w.clearFailure()
			w.state = KeepAliveStopped
			w.lastMsg = "已关闭"
			w.nextChk = nil
			if done := m.stopWorkerLocked(w); done != nil {
				stopped = append(stopped, done)
			}
		}
	}
	m.mu.Unlock()
	for _, done := range stopped {
		<-done
	}
	// In-flight probes may have completed while their workers were stopping.
	m.mu.Lock()
	for _, id := range m.order {
		w := m.workers[id]
		if !w.rule.Enabled {
			w.releaseExit()
			w.clearFailure()
			w.state = KeepAliveStopped
			w.lastMsg = "已关闭"
			w.nextChk = nil
		}
	}
	snap := m.snapshotLocked()
	m.broker.Publish(EventKeepAlive, snap)
	m.mu.Unlock()
	return snap
}

// TriggerNow wakes a specific rule (or all enabled rules when ruleID == "").
// Rules that are already online remain in KeepAliveOnline while probing so the
// UI badge does not flicker green -> blue -> green on fast status checks.
func (m *KeepAliveManager) TriggerNow(ruleID string) KeepAliveSnapshot {
	snap, _ := m.triggerNow(ruleID)
	return snap
}

func (m *KeepAliveManager) triggerNow(ruleID string) (KeepAliveSnapshot, bool) {
	m.configMu.Lock()
	defer m.configMu.Unlock()
	m.mu.Lock()
	if w := m.workers[ruleID]; ruleID != "" && (w == nil || !w.rule.Enabled) {
		snap := m.snapshotLocked()
		m.mu.Unlock()
		return snap, false
	}
	for _, id := range m.order {
		if ruleID != "" && id != ruleID {
			continue
		}
		w := m.workers[id]
		if w != nil && w.rule.Enabled {
			if w.lockBlocked {
				m.startWorkerLocked(w)
				continue
			}
			if w.pauseReason != "" {
				if ruleID == "" || w.pauseReason == "reauthorize" {
					continue
				}
				if !m.resumeCredentialLocked(w, retryRule) {
					continue
				}
			}
			w.clearFailure()
			if w.state != KeepAliveOnline {
				w.failures = 0
				w.state = KeepAliveReconnecting
				w.lastMsg = "正在检查并重连"
			}
			signalWake(w.wakeCh)
		}
	}
	snap := m.snapshotLocked()
	m.broker.Publish(EventKeepAlive, snap)
	m.mu.Unlock()
	return snap, true
}

func signalWake(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

func isPausedState(state KeepAliveState) bool {
	switch state {
	case KeepAlivePausedConflict, KeepAlivePausedAuthError, KeepAlivePausedInteraction, KeepAliveError:
		return true
	default:
		return false
	}
}

func (m *KeepAliveManager) workerLoop(ctx context.Context, w *ruleWorker, stopCh <-chan struct{}, doneCh chan<- struct{}) {
	defer close(doneCh)

	timer := time.NewTimer(time.Hour)
	timer.Stop()
	defer timer.Stop()

	for {
		m.mu.Lock()
		if ctx.Err() != nil {
			m.mu.Unlock()
			return
		}
		rule := w.rule
		state := w.state
		m.mu.Unlock()

		var wait time.Duration
		if rule.Enabled && !isPausedState(state) {
			wait = m.runRuleOnce(ctx, w, rule)
		}

		m.mu.Lock()
		if ctx.Err() != nil {
			m.mu.Unlock()
			return
		}
		if wait > 0 && !isPausedState(w.state) {
			next := time.Now().UTC().Add(wait)
			w.nextChk = &next
			m.broker.Publish(EventKeepAlive, m.snapshotLocked())
			timer.Reset(wait)
		} else {
			w.nextChk = nil
			timer.Stop()
		}
		m.mu.Unlock()

		select {
		case <-ctx.Done():
			return
		case <-stopCh:
			return
		case <-w.wakeCh:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
		case <-timer.C:
		}
	}
}

// runRuleOnce executes a single PROTO-LOGIN-001 compliant check/re-login cycle
// for one rule (specific NIC + Profile).
func (m *KeepAliveManager) runRuleOnce(ctx context.Context, w *ruleWorker, rule KeepAliveRule) time.Duration {
	checkCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	m.mu.Lock()
	w.attemptCancel = cancel
	m.mu.Unlock()
	defer func() {
		cancel()
		m.mu.Lock()
		w.attemptCancel = nil
		m.mu.Unlock()
	}()

	now := time.Now().UTC()
	target, grant, err := m.ruleAccess(rule, inspectRule, "")
	if err != nil {
		grant.Pause = "reauthorize"
	}
	if grant.Pause != "" {
		return m.pauseRule(ctx, w, grant)
	}
	expectedUser := target.src.Username
	reqOpts := app.RequestOptions{
		Profile:    rule.Profile,
		BindIP:     strings.TrimSpace(rule.BindIP),
		BindPolicy: app.BindDefaultRoute,
	}
	if reqOpts.BindIP != "" {
		reqOpts.BindPolicy = app.BindExplicitIP
	}

	if err := checkCtx.Err(); err != nil {
		return m.recordRuleFailure(ctx, now, w, rule, err)
	}
	status, err := m.gateway.Status(checkCtx, reqOpts)
	if err != nil {
		return m.recordRuleFailure(ctx, now, w, rule, err)
	}
	if status.Session != ipgw.SessionOnline && status.Session != ipgw.SessionOffline {
		return m.recordRuleFailure(ctx, now, w, rule, &ipgw.Error{Code: ipgw.CodeProtocolChanged, Message: "unknown gateway session"})
	}

	if m.bg != nil {
		current, approval, e := m.ruleAccess(rule, inspectRule, "")
		if e != nil || current.binding != target.binding || approval != grant {
			if approval.Pause == "" {
				approval.Pause = "reauthorize"
			}
			return m.pauseRule(ctx, w, approval)
		}
	}
	m.mu.Lock()
	if ctx.Err() != nil || w.pauseReason != "" {
		m.mu.Unlock()
		return 0
	}
	// The global status represents the default route.
	if reqOpts.BindPolicy == app.BindDefaultRoute {
		m.broker.Publish(EventStatus, status)
	}

	if status.Session == ipgw.SessionOnline {
		if status.Username == expectedUser {
			w.lastChk = &now
			w.failures = 0
			w.clearFailure()
			w.state = KeepAliveOnline
			w.username = status.Username
			if status.OnlineIP.IsValid() {
				w.onlineIP = status.OnlineIP.String()
			}
			w.lastMsg = "在线"
			snap := m.snapshotLocked()
			m.broker.Publish(EventKeepAlive, snap)
			m.mu.Unlock()
			return time.Duration(rule.IntervalSeconds) * time.Second
		}

		// Different account online on this NIC.
		if !rule.AutoSwitch {
			w.lastChk = &now
			w.clearFailure()
			w.lastCode = string(ipgw.CodeSessionConflict)
			w.state = KeepAlivePausedConflict
			w.username = status.Username
			w.lastMsg = "检测到异账号在线，保活已暂停"
			snap := m.snapshotLocked()
			m.broker.Publish(EventKeepAlive, snap)
			m.mu.Unlock()
			m.broker.RecordActivity("keepalive", "paused", string(ipgw.CodeSessionConflict), "异账号在线，保活已暂停")
			return 0
		}
	}

	// Offline or auto_switch enabled: attempt re-login on this NIC.
	w.clearFailure()
	w.state = KeepAliveReconnecting
	w.lastChk = &now
	w.lastMsg = "正在尝试重连…"
	snap := m.snapshotLocked()
	m.broker.Publish(EventKeepAlive, snap)
	m.mu.Unlock()

	if err := checkCtx.Err(); err != nil {
		return m.recordRuleFailure(ctx, now, w, rule, err)
	}
	res, err := m.loginTarget(checkCtx, rule, reqOpts, status, target, grant)
	if err != nil {
		if ctx.Err() != nil {
			return 0
		}
		if m.bg != nil {
			reason := credentialReason(err)
			switch {
			case errors.Is(err, errNoSilentSwitch):
				reason = "credential_unavailable"
			case reason == "authorization_changed":
				reason = "reauthorize"
			}
			if reason != "" {
				return m.pauseRule(ctx, w, m.storeOutcome(rule, grant, reason))
			}
		}
		return m.recordRuleFailure(ctx, now, w, rule, err)
	}
	if grant.WakeUsed {
		if g := m.storeOutcome(rule, grant, ""); g.Pause != "" {
			return m.pauseRule(ctx, w, g)
		}
	}

	m.mu.Lock()
	if ctx.Err() != nil || w.pauseReason != "" {
		m.mu.Unlock()
		return 0
	}
	if reqOpts.BindPolicy == app.BindDefaultRoute {
		m.broker.Publish(EventStatus, res.Status)
	}
	w.lastChk = &now
	w.failures = 0
	w.clearFailure()
	w.state = KeepAliveOnline
	w.username = res.Status.Username
	if res.Status.OnlineIP.IsValid() {
		w.onlineIP = res.Status.OnlineIP.String()
	}
	w.lastMsg = "已重连 (" + string(res.Outcome) + ")"
	snap = m.snapshotLocked()
	m.mu.Unlock()
	m.broker.Publish(EventKeepAlive, snap)
	m.broker.RecordActivity("keepalive", string(res.Outcome), "", "保活重连成功")
	return time.Duration(rule.IntervalSeconds) * time.Second
}

func pauseMessage(code ipgw.ErrorCode, helpID string) string {
	switch helpID {
	case ipgw.HelpIDArrearage:
		return "账号欠费"
	case ipgw.HelpIDReconnect:
		return "需要重新连接网络"
	case ipgw.HelpIDDeviceLimit:
		return "在线设备达到上限"
	case ipgw.HelpIDCASCredentials:
		return "统一认证未接受账号或凭据"
	}
	switch code {
	case ipgw.CodeAuthentication:
		return "认证失败"
	case ipgw.CodeConfig, ipgw.CodeInvalidArgument:
		return "保活配置异常"
	case ipgw.CodeUnsupported:
		return "当前配置不受支持"
	case ipgw.CodeInteractionRequired:
		return "需要人工验证"
	case ipgw.CodeSessionConflict:
		return "其他账号在线"
	case ipgw.CodeProtocolChanged:
		return "网关协议发生变化"
	case ipgw.CodeNetwork:
		return "网络异常"
	default:
		return "保活发生内部错误"
	}
}

func (m *KeepAliveManager) recordRuleFailure(ctx context.Context, now time.Time, w *ruleWorker, rule KeepAliveRule, err error) time.Duration {
	code := ipgw.CodeOf(err)
	helpID := ipgw.BusinessHelpIDOf(err)
	msg := pauseMessage(code, helpID)
	state := KeepAliveError
	switch code {
	case ipgw.CodeAuthentication, ipgw.CodeConfig, ipgw.CodeInvalidArgument, ipgw.CodeUnsupported:
		state = KeepAlivePausedAuthError
	case ipgw.CodeInteractionRequired:
		state = KeepAlivePausedInteraction
	case ipgw.CodeSessionConflict:
		state = KeepAlivePausedConflict
	case ipgw.CodeNetwork:
		if keepalive.Retryable(err) {
			state = KeepAliveReconnecting
			msg = "网络暂时不可用，等待重试"
		}
	case ipgw.CodeProtocolChanged:
	default:
		code = ipgw.CodeInternal
	}
	m.mu.Lock()
	if ctx.Err() != nil || w.pauseReason != "" {
		m.mu.Unlock()
		return 0
	}
	w.clearFailure()
	w.lastChk = &now
	w.lastCode, w.lastHelpID, w.lastMsg, w.state = string(code), helpID, msg, state
	var wait time.Duration
	if state == KeepAliveReconnecting {
		w.failures++
		wait = computeBackoff(rule.IntervalSeconds, rule.MaxBackoffSeconds, w.failures)
	}
	m.broker.Publish(EventKeepAlive, m.snapshotLocked())
	m.mu.Unlock()
	m.broker.RecordActivity("keepalive", string(state), string(code), msg)
	return wait
}

func computeBackoff(baseSec, maxSec, failures int) time.Duration {
	if failures <= 1 {
		return time.Duration(baseSec) * time.Second
	}
	shift := failures - 1
	if shift > 6 {
		shift = 6
	}
	wait := baseSec << shift
	if wait > maxSec || wait <= 0 {
		wait = maxSec
	}
	return time.Duration(wait) * time.Second
}

// SortedRuleIDs is a helper for deterministic testing.
func (m *KeepAliveManager) SortedRuleIDs() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.order))
	copy(out, m.order)
	sort.Strings(out)
	return out
}
