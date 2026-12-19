package webui

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

type systemInfoResponse struct {
	CanSelfUpdate             bool   `json:"can_self_update"`
	UpdateMethod              string `json:"update_method"`
	SelfUpdateDisabledReason  string `json:"self_update_disabled_reason,omitempty"`
	InstallDir                string `json:"install_dir,omitempty"`
	RuntimeMode               string `json:"runtime_mode"` // "desktop" | "docker" | "local_web"
	Version                   string `json:"version"`
	CoreVersion               string `json:"core_version"`
	OS                        string `json:"os"`
	Arch                      string `json:"arch"`
	ListenAddr                string `json:"listen_addr"`
	ConfigDir                 string `json:"config_dir"`
	ConfigFile                string `json:"config_file"`
	StateFile                 string `json:"state_file"`
	LogDir                    string `json:"log_dir"`
	DataDirectoryState        string `json:"data_directory_state,omitempty"`
	DataWritable              bool   `json:"data_writable"`
	AuthRequired              bool   `json:"auth_required"`
	SecureCredentialTransport bool   `json:"secure_credential_transport"`
	CanOpenPaths              bool   `json:"can_open_paths"`
}

func detectRuntimeMode(desktopMode bool) string {
	if desktopMode {
		return "desktop"
	}
	if isRunningInDocker() {
		return "docker"
	}
	return "local_web"
}

func isRunningInDocker() bool {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("IPGW_RUNTIME")), "docker") {
		return true
	}
	_, err := os.Stat("/.dockerenv")
	return err == nil
}

func dataDirectoryState(dir string) string {
	if strings.TrimSpace(dir) == "" {
		return "unavailable"
	}
	if err := config.CheckPrivateDirectory(dir); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "uninitialized"
		}
		return "invalid"
	}
	return "ready"
}

// Use the same private-directory check for system info, diagnostics and WebUI settings.
func configDirectoryStatus(dir string) (state string, writable bool) {
	state = dataDirectoryState(dir)
	return state, state == "ready" && probeDirectoryWritable(dir)
}

func checkConfigDirWritable(dir string) bool {
	_, writable := configDirectoryStatus(dir)
	return writable
}

// probeDirectoryWritable checks an existing directory without creating it or
// changing its permissions. An empty path must not fall back to os.TempDir.
func probeDirectoryWritable(dir string) bool {
	if strings.TrimSpace(dir) == "" {
		return false
	}
	f, err := os.CreateTemp(dir, ".ipgw-writecheck-*")
	if err != nil {
		return false
	}
	name := f.Name()
	return errors.Join(f.Close(), os.Remove(name)) == nil
}

func (s *Server) resolvedConfigPaths() (configDir, configFile, stateFile, logDir string) {
	configDir = strings.TrimSpace(s.opts.ConfigBaseDir)
	configFile = strings.TrimSpace(s.opts.ConfigFilePath)
	if configFile == "" && configDir != "" {
		configFile = filepath.Join(configDir, "config.yaml")
	}
	if configDir != "" {
		stateFile = filepath.Join(configDir, "webui-state.json")
		logDir = filepath.Join(configDir, "logs")
	}
	return configDir, configFile, stateFile, logDir
}

func (s *Server) handleSystemInfo(w http.ResponseWriter, r *http.Request) {
	desktopMode := s.opts.OnOpenDashboard != nil || s.opts.Autostart != nil || s.opts.Window != nil
	configDir, configFile, stateFile, logDir := s.resolvedConfigPaths()

	capability := DetectSelfUpdateCapability(desktopMode)
	configState, configWritable := configDirectoryStatus(configDir)
	writeOKJSON(w, http.StatusOK, systemInfoResponse{
		CanSelfUpdate:             capability.CanSelfUpdate,
		UpdateMethod:              capability.UpdateMethod,
		SelfUpdateDisabledReason:  capability.DisabledReason,
		InstallDir:                capability.InstallDir,
		RuntimeMode:               detectRuntimeMode(desktopMode),
		Version:                   s.opts.Version,
		CoreVersion:               s.opts.CoreVersion,
		OS:                        runtime.GOOS,
		Arch:                      runtime.GOARCH,
		ListenAddr:                s.opts.ListenAddr,
		ConfigDir:                 configDir,
		ConfigFile:                configFile,
		StateFile:                 stateFile,
		LogDir:                    logDir,
		DataDirectoryState:        configState,
		DataWritable:              configWritable,
		AuthRequired:              s.auth.required(),
		SecureCredentialTransport: s.isSecureTransport(r),
		CanOpenPaths:              desktopMode && s.opts.OpenPath != nil,
	})
}

func (s *Server) handleDesktopOpenPath(w http.ResponseWriter, r *http.Request) {
	if s.opts.OpenPath == nil {
		writeErrorJSON(w, http.StatusNotFound, "unsupported", "opening local paths is only available in desktop mode", false)
		return
	}
	var req struct {
		Target string `json:"target"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "invalid JSON request body", false)
		return
	}
	configDir, configFile, stateFile, logDir := s.resolvedConfigPaths()
	var resolved string
	var ensureDir string
	switch strings.TrimSpace(req.Target) {
	case "config_dir":
		resolved = configDir
		ensureDir = configDir
	case "config_file":
		resolved = configFile
		ensureDir = configDir
	case "state_file":
		resolved = stateFile
		ensureDir = configDir
	case "log_dir":
		resolved = logDir
		ensureDir = logDir
	default:
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "target must be one of: config_dir, config_file, state_file, log_dir", false)
		return
	}
	if resolved == "" {
		writeErrorJSON(w, http.StatusBadRequest, "config_unavailable", "target path is unavailable", false)
		return
	}
	if config.EnsurePrivateDirectory(configDir) != nil || ensureDir == logDir && ensureLogDirectory(logDir) != nil {
		writeErrorJSON(w, 500, "config", "配置目录权限异常，请检查目录权限", false)
		return
	}
	// If the requested file does not exist yet, open its parent directory so the user still lands cleanly.
	if req.Target == "config_file" || req.Target == "state_file" {
		if _, err := os.Stat(resolved); errors.Is(err, os.ErrNotExist) && configDir != "" {
			resolved = configDir
		}
	}
	if err := s.opts.OpenPath(resolved); err != nil {
		s.logger.Logf(LogWarn, "desktop", "failed to open local path (%s): %v", req.Target, err)
		writeErrorJSON(w, http.StatusInternalServerError, "open_failed", err.Error(), false)
		return
	}
	s.logger.Logf(LogInfo, "desktop", "opened local path: %s", req.Target)
	writeOKJSON(w, http.StatusOK, map[string]any{"opened": req.Target})
}

// --- Secret-Free Configuration Backup & Restore ---

type configBackupPayload struct {
	SchemaVersion  int             `json:"schema_version"`
	ExportedAt     time.Time       `json:"exported_at"`
	AppVersion     string          `json:"app_version"`
	DefaultProfile string          `json:"default_profile,omitempty"`
	Profiles       []profileItem   `json:"profiles"`
	Preferences    Preferences     `json:"preferences"`
	KeepAliveRules []KeepAliveRule `json:"keepalive_rules,omitempty"`
}

func (s *Server) handleSystemBackup(w http.ResponseWriter, r *http.Request) {
	cfg, _, err := s.opts.Store.Load()
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "config_error", err.Error(), false)
		return
	}
	profiles := make([]profileItem, 0, len(cfg.Profiles))
	for name, p := range cfg.Profiles {
		profiles = append(profiles, profileItem{
			Name:       name,
			Username:   p.Username,
			Credential: p.Credential,
			BindIP:     p.Network.BindIP,
			Switch:     p.Switch,
			QRProvider: p.QRProvider,
			IsDefault:  name == cfg.DefaultProfile,
		})
	}
	payload := configBackupPayload{
		SchemaVersion:  1,
		ExportedAt:     time.Now().UTC(),
		AppVersion:     s.opts.Version,
		DefaultProfile: cfg.DefaultProfile,
		Profiles:       profiles,
		Preferences:    s.stateStore.Preferences(),
		KeepAliveRules: s.stateStore.KeepAliveRules(),
	}
	s.logger.Log(LogInfo, "webui", "exported secret-free configuration backup")
	writeOKJSON(w, http.StatusOK, payload)
}

func (s *Server) handleSystemRestore(w http.ResponseWriter, r *http.Request) {
	var req configBackupPayload
	if err := decodeJSONBody(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "invalid backup JSON payload", false)
		return
	}
	if req.SchemaVersion != 1 {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "unsupported backup schema_version (expected 1)", false)
		return
	}

	if err := s.opts.Store.Update(func(cfg *config.Config) error {
		nextProfiles := make(map[string]config.Profile, len(req.Profiles))
		for _, p := range req.Profiles {
			name := strings.TrimSpace(p.Name)
			if name == "" || strings.TrimSpace(p.Username) == "" {
				return errors.New("each profile must include non-empty name and username")
			}
			nextProfiles[name] = config.Profile{
				Username:   strings.TrimSpace(p.Username),
				Credential: p.Credential,
				Network:    config.Network{BindIP: strings.TrimSpace(p.BindIP)},
				Switch:     p.Switch,
				QRProvider: p.QRProvider,
			}
		}
		cfg.Profiles = nextProfiles
		cfg.DefaultProfile = strings.TrimSpace(req.DefaultProfile)
		if cfg.DefaultProfile != "" {
			if _, ok := cfg.Profiles[cfg.DefaultProfile]; !ok {
				cfg.DefaultProfile = ""
			}
		}
		return cfg.Validate()
	}); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", err.Error(), false)
		return
	}

	s.pruneBillHistory()
	s.keepAlive.refreshAuth()
	prefs, err := s.stateStore.SetPreferences(req.Preferences)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "state_error", err.Error(), false)
		return
	}
	s.syncWindowPreferences()
	if lvl, ok := ParseLogLevel(prefs.LogLevel); ok {
		s.logger.SetLevel(lvl)
	}
	if len(req.KeepAliveRules) > 0 {
		for _, rule := range req.KeepAliveRules {
			if _, err := s.keepAlive.RestoreRule(rule); err != nil {
				writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", err.Error(), false)
				return
			}
		}
	}

	s.broker.RecordActivity("system_restore", "ok", "", fmt.Sprintf("restored %d profiles & %d auto-reconnect rules", len(req.Profiles), len(req.KeepAliveRules)))
	writeOKJSON(w, http.StatusOK, map[string]any{
		"profiles_restored": len(req.Profiles),
		"rules_restored":    len(req.KeepAliveRules),
		"preferences":       prefs,
	})
}

func (s *Server) handleSystemDiagnostics(w http.ResponseWriter, r *http.Request) {
	desktopMode := s.opts.OnOpenDashboard != nil || s.opts.Autostart != nil || s.opts.Window != nil
	configDir, _, _, logDir := s.resolvedConfigPaths()
	kaSnap := s.keepAlive.Snapshot()
	logSnap := s.logger.Snapshot()

	var b strings.Builder
	b.WriteString("=== IPGW-Meta Sanitized Diagnostics ===\n")
	fmt.Fprintf(&b, "Timestamp: %s\n", time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(&b, "App Version: %s (Core: %s)\n", s.opts.Version, s.opts.CoreVersion)
	fmt.Fprintf(&b, "Runtime: %s (%s/%s)\n", detectRuntimeMode(desktopMode), runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(&b, "Listen: %s (AuthRequired: %v, SecureTransport: %v)\n", s.opts.ListenAddr, s.auth.required(), s.isSecureTransport(r))
	fmt.Fprintf(&b, "ConfigDirWritable: %v (ConfigDir set: %v, LogDir set: %v)\n", checkConfigDirWritable(configDir), configDir != "", logDir != "")
	fmt.Fprintf(&b, "AutoReconnect: state=%s enabled=%d/%d online=%d\n", kaSnap.State, kaSnap.EnabledCount, len(kaSnap.Rules), kaSnap.OnlineCount)
	fmt.Fprintf(&b, "Logger: level=%s recording=%v file_bytes=%d buffered=%d\n", logSnap.Level, logSnap.Recording, logSnap.FileSizeBytes, len(logSnap.Entries))
	b.WriteString("\n--- Recent Logs (last 30) ---\n")
	start := 0
	if len(logSnap.Entries) > 30 {
		start = len(logSnap.Entries) - 30
	}
	for _, e := range logSnap.Entries[start:] {
		b.WriteString(formatLogLine(e))
	}

	writeOKJSON(w, http.StatusOK, map[string]any{"text": b.String()})
}

// --- WebUI Server Security Config API (ipgw-web.yaml) ---

type WebConfigResponse struct {
	ConfigPath string         `json:"config_path"`
	Writable   bool           `json:"writable"`
	Config     WebConfig      `json:"config"`
	Locks      WebConfigLocks `json:"locks"`
}

func (s *Server) resolvedWebConfigPath() string {
	if strings.TrimSpace(s.opts.WebConfigPath) != "" {
		return s.opts.WebConfigPath
	}
	configDir, _, _, _ := s.resolvedConfigPaths()
	return DefaultWebConfigPath(configDir)
}

func (s *Server) handleWebConfigGet(w http.ResponseWriter, _ *http.Request) {
	cfgPath := s.resolvedWebConfigPath()
	snap := s.securityPolicy.Snapshot()
	snap.Listen = s.opts.ListenAddr
	writeOKJSON(w, http.StatusOK, WebConfigResponse{
		ConfigPath: cfgPath,
		Writable:   cfgPath != "" && checkConfigDirWritable(filepath.Dir(cfgPath)),
		Config:     snap,
		Locks:      s.opts.WebConfigLocks,
	})
}

func (s *Server) handleWebConfigPut(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TrustProxy             *bool     `json:"trust_proxy"`
		TrustedProxies         *[]string `json:"trusted_proxies"`
		AllowedOrigins         *[]string `json:"allowed_origins"`
		ClickjackingProtection *bool     `json:"clickjacking_protection"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "invalid JSON request body", false)
		return
	}

	cur := s.securityPolicy.Snapshot()
	cur.Listen = s.opts.ListenAddr
	next := cur
	locks := s.opts.WebConfigLocks
	if req.TrustProxy != nil && !locks.TrustProxy {
		next.TrustProxy = *req.TrustProxy
	}
	if req.TrustedProxies != nil && !locks.TrustedProxies {
		next.TrustedProxies = *req.TrustedProxies
	}
	if req.AllowedOrigins != nil && !locks.AllowedOrigins {
		next.AllowedOrigins = *req.AllowedOrigins
	}
	if req.ClickjackingProtection != nil && !locks.ClickjackingProtection {
		v := *req.ClickjackingProtection
		next.ClickjackingProtection = &v
	}

	next = next.Normalized()
	if err := ValidateWebConfig(next); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", err.Error(), false)
		return
	}

	cfgPath := s.resolvedWebConfigPath()
	if cfgPath != "" {
		if err := SaveWebConfig(cfgPath, next); err != nil {
			writeErrorJSON(w, http.StatusInternalServerError, "config_save_failed", fmt.Sprintf("保存配置失败: %v", err), false)
			return
		}
	}
	if err := s.securityPolicy.Update(next); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "policy_update_failed", err.Error(), false)
		return
	}
	s.logger.Logf(LogInfo, "webui", "web security config updated (trust_proxy=%v, trusted_proxies=%d, allowed_origins=%d, clickjacking=%v)",
		next.TrustProxy, len(next.TrustedProxies), len(next.AllowedOrigins), next.ClickjackingEnabled())

	snap := s.securityPolicy.Snapshot()
	snap.Listen = s.opts.ListenAddr
	writeOKJSON(w, http.StatusOK, WebConfigResponse{
		ConfigPath: cfgPath,
		Writable:   cfgPath != "" && checkConfigDirWritable(filepath.Dir(cfgPath)),
		Config:     snap,
		Locks:      locks,
	})
}

// --- Logs API ---

func (s *Server) handleLogsGet(w http.ResponseWriter, r *http.Request) {
	writeOKJSON(w, http.StatusOK, s.logger.Snapshot())
}

func (s *Server) handleLogsRecording(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "invalid JSON request body", false)
		return
	}
	if err := s.logger.SetRecording(req.Enabled); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "log_error", err.Error(), false)
		return
	}
	if req.Enabled {
		s.logger.Log(LogInfo, "webui", "disk log recording started")
	} else {
		s.logger.Log(LogInfo, "webui", "disk log recording paused")
	}
	writeOKJSON(w, http.StatusOK, s.logger.Snapshot())
}

func (s *Server) handleLogsLevel(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Level string `json:"level"`
	}
	if err := decodeJSONBody(r, &req); err != nil && !errors.Is(err, io.EOF) {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "invalid JSON request body", false)
		return
	}
	lvl, ok := ParseLogLevel(req.Level)
	if !ok {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "level must be one of: debug, info, warn, error", false)
		return
	}
	s.logger.SetLevel(lvl)
	prefs := s.stateStore.Preferences()
	prefs.LogLevel = string(lvl)
	_, _ = s.stateStore.SetPreferences(prefs)
	s.logger.Logf(LogInfo, "webui", "log level changed to %s", lvl)
	writeOKJSON(w, http.StatusOK, s.logger.Snapshot())
}

func (s *Server) handleLogsClear(w http.ResponseWriter, r *http.Request) {
	s.logger.Clear()
	writeOKJSON(w, http.StatusOK, s.logger.Snapshot())
}

func (s *Server) handleLogsDownload(w http.ResponseWriter, r *http.Request) {
	text := s.logger.ExportText()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="ipgw-meta.log"`)
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, text)
}

func (s *Server) handleDesktopOpenHelp(w http.ResponseWriter, r *http.Request) {
	if s.opts.OpenHelp == nil || s.opts.Window == nil {
		writeErrorJSON(w, 404, "unsupported", "仅桌面端支持", false)
		return
	}
	var req struct {
		Target string `json:"target"`
	}
	targets := map[string]string{
		"cas_reset": "https://pass.neu.edu.cn/tpass/pwd",
		"ipgw_key":  "https://ipgw.neu.edu.cn/ipgw-key/",
		"website":   "https://ipgw.unbalancedcat.cn/",
	}
	if err := decodeJSONBody(r, &req); err != nil || targets[req.Target] == "" {
		writeErrorJSON(w, 400, "invalid_argument", "请选择支持的帮助页面", false)
		return
	}
	if err := s.opts.OpenHelp(targets[req.Target]); err != nil {
		writeErrorJSON(w, 500, "open_failed", "请复制网址后在浏览器中打开", false)
		return
	}
	writeOKJSON(w, http.StatusOK, map[string]bool{"opened": true})
}
