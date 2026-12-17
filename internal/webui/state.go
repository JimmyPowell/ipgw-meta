package webui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

// Preferences stores strictly non-secret UI and desktop startup settings.
type Preferences struct {
	DevHistoryPreview   *bool  `json:"dev_history_preview,omitempty"`
	WindowMode          string `json:"window_mode,omitempty"`
	MiniAlwaysOnTop     bool   `json:"mini_always_on_top,omitempty"`
	SilentStart         bool   `json:"silent_start"`
	CloseToTray         bool   `json:"close_to_tray"`
	DefaultQRProvider   string `json:"default_qr_provider"` // "neu" | "wechat"
	LogLevel            string `json:"log_level"`           // "debug" | "info" | "warn" | "error"
	AutoCheckUpdate     *bool  `json:"auto_check_update,omitempty"`
	ConfirmBeforeLogout *bool  `json:"confirm_before_logout,omitempty"`
}

func boolPtr(v bool) *bool { return &v }

func DefaultPreferences() Preferences {
	return Preferences{
		WindowMode:          "full",
		SilentStart:         false,
		CloseToTray:         true,
		DefaultQRProvider:   "neu",
		LogLevel:            "info",
		AutoCheckUpdate:     boolPtr(true),
		ConfirmBeforeLogout: boolPtr(true),
	}
}

func (p Preferences) normalized() Preferences {
	if p.WindowMode != "mini" {
		p.WindowMode = "full"
	}
	if p.DefaultQRProvider != "wechat" {
		p.DefaultQRProvider = "neu"
	}
	switch p.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		p.LogLevel = "info"
	}
	if p.AutoCheckUpdate == nil {
		p.AutoCheckUpdate = boolPtr(true)
	}
	if p.ConfirmBeforeLogout == nil {
		p.ConfirmBeforeLogout = boolPtr(true)
	}
	return p
}

// UIState is persisted as webui-state.json alongside config.yaml.
// It MUST NEVER contain passwords, Gateway Keys, phone numbers, cookies, or tickets.
type UIState struct {
	BillingIntroPending    bool            `json:"billing_intro_pending,omitempty"`
	PausedKeepAliveRuleIDs []string        `json:"paused_keepalive_rule_ids,omitempty"`
	Preferences            Preferences     `json:"preferences"`
	KeepAliveRules         []KeepAliveRule `json:"keepalive_rules,omitempty"`
	LastSeenVersion        string          `json:"last_seen_version,omitempty"`
	DesktopTrayMode        TrayMode        `json:"desktop_tray_mode,omitempty"`
}

func DefaultUIState() UIState {
	return UIState{
		Preferences:    DefaultPreferences(),
		KeepAliveRules: nil,
	}
}

type StateStore struct {
	loadErr error
	path    string

	mu    sync.RWMutex
	state UIState
}

func NewStateStore(baseDir string) *StateStore {
	s := &StateStore{
		state: DefaultUIState(),
	}
	if baseDir != "" {
		s.path = filepath.Join(baseDir, "webui-state.json")
		s.loadErr = s.loadFromDisk()
	}
	return s
}

func (s *StateStore) loadFromDisk() error {
	if s.path == "" {
		return nil
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	var loaded UIState
	// Default CloseToTray to true before unmarshalling in case an older file lacks it.
	loaded.Preferences = DefaultPreferences()
	if err := json.Unmarshal(data, &loaded); err != nil {
		return err
	}
	loaded.Preferences = loaded.Preferences.normalized()
	for i := range loaded.KeepAliveRules {
		loaded.KeepAliveRules[i] = loaded.KeepAliveRules[i].normalized()
	}
	s.mu.Lock()
	s.state = loaded
	s.mu.Unlock()
	return nil
}

func (s *StateStore) saveLocked() error {
	if s.loadErr != nil {
		return s.loadErr
	}
	if s.path == "" {
		return nil
	}
	data, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	if err := config.EnsurePrivateDirectory(filepath.Dir(s.path)); err != nil {
		return err
	}
	return config.WritePrivateFile(s.path, data)
}

func (s *StateStore) Preferences() Preferences {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.Preferences
}

func (s *StateStore) SetPreferences(p Preferences) (Preferences, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.DevHistoryPreview == nil {
		p.DevHistoryPreview = s.state.Preferences.DevHistoryPreview
	}
	return s.setPreferencesLocked(p.normalized())
}

// UpdateWindowPreferences merges desktop changes with the latest saved preferences.
// An empty mode or nil onTop leaves that property untouched.
func (s *StateStore) UpdateWindowPreferences(mode string, onTop *bool) (Preferences, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.state.Preferences
	if mode != "" {
		p.WindowMode = mode
	}
	if onTop != nil {
		p.MiniAlwaysOnTop = *onTop
	}
	if p == s.state.Preferences {
		return p, nil
	}
	if p.DevHistoryPreview == nil {
		p.DevHistoryPreview = s.state.Preferences.DevHistoryPreview
	}
	return s.setPreferencesLocked(p.normalized())
}

func (s *StateStore) setPreferencesLocked(p Preferences) (Preferences, error) {
	previous := s.state.Preferences
	s.state.Preferences = p
	if err := s.saveLocked(); err != nil {
		s.state.Preferences = previous
		return previous, err
	}
	return p, nil
}

func (s *StateStore) KeepAliveRules() []KeepAliveRule {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]KeepAliveRule, len(s.state.KeepAliveRules))
	copy(out, s.state.KeepAliveRules)
	return out
}

func (s *StateStore) SetKeepAliveRules(rules []KeepAliveRule) error {
	return s.setKeepAliveRules(rules, nil)
}

// A non-nil paused pointer commits the pause memory and rules in one write.
func (s *StateStore) setKeepAliveRules(rules []KeepAliveRule, paused *[]string) error {
	cp := make([]KeepAliveRule, len(rules))
	for i, r := range rules {
		cp[i] = r.normalized()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	previousRules := s.state.KeepAliveRules
	previousPaused := s.state.PausedKeepAliveRuleIDs
	if paused != nil {
		s.state.PausedKeepAliveRuleIDs = append([]string(nil), (*paused)...)
	}
	s.state.KeepAliveRules = cp
	if err := s.saveLocked(); err != nil {
		s.state.KeepAliveRules = previousRules
		s.state.PausedKeepAliveRuleIDs = previousPaused
		return err
	}
	return nil
}

func (s *StateStore) PausedKeepAliveRuleIDs() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]string(nil), s.state.PausedKeepAliveRuleIDs...)
}

func (s *StateStore) SetPausedKeepAliveRuleIDs(ids []string) error {
	var unique []string
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id != "" && !seen[id] {
			unique = append(unique, id)
			seen[id] = true
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.PausedKeepAliveRuleIDs = unique
	return s.saveLocked()
}

func (s *StateStore) LastSeenVersion() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.LastSeenVersion
}

func (s *StateStore) SetLastSeenVersion(ver string) error {
	return s.setIntroduction(strings.TrimSpace(ver), false)
}

func (s *StateStore) setIntroduction(version string, billing bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := s.state
	s.state.LastSeenVersion = version
	s.state.BillingIntroPending = billing
	if err := s.saveLocked(); err != nil {
		s.state = previous
		return err
	}
	return nil
}

func (s *StateStore) billingPending() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.BillingIntroPending
}
