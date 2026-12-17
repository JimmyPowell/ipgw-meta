package webui

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

// AutostartController is optionally provided by the desktop shell (Wails v3)
// so users can toggle OS login autostart from the Settings UI.
type AutostartController interface {
	IsEnabled() (bool, error)
	SetEnabled(enabled bool) error
}

// WindowController is optionally provided by the frameless desktop shell so
// the immersive WebUI top bar can minimize, maximize, hide, drag, or resize the window.
type WindowController interface {
	Minimize()
	ToggleMaximise()
	Close()
	StartDrag()
	StartResize(edge string)
	SetMode(mode string) error
	SetAlwaysOnTop(enabled bool) error
	TrayDrag(anchorX, anchorY *int32)
	TrayDrop(dx, dy int) error
	TrayClose()
	TrayExpand() error
}

type Options struct {
	ListenAddr       string
	AdminToken       string
	TrustProxyHTTPS  bool
	WebConfig        *WebConfig
	WebConfigPath    string
	WebConfigLocks   WebConfigLocks
	Version          string
	CoreVersion      string
	ConfigBaseDir    string
	ConfigFilePath   string
	StateStore       *StateStore
	Logger           *LogManager
	KeepAlive        KeepAliveConfig
	Gateway          Gateway
	Store            ProfileStore
	Keyring          config.KeyringBackend
	UIReleasesURL    string
	OnOpenDashboard  func()
	OpenPath         func(path string) error
	OpenHelp         func(string) error
	OnRequestRestart func()
	Autostart        AutostartController
	Window           WindowController
	TrayMode         TrayModeController
}

type Server struct {
	bg             *backgroundAuth
	previewClaimed atomic.Bool
	introduction   introLease
	archive        archive
	history        historyManager
	trendKey       string
	opts           Options
	build          buildMetadata
	auth           *authManager
	securityPolicy *SecurityPolicy
	broker         *EventBroker
	stateStore     *StateStore
	logger         *LogManager
	selfUpdater    *SelfUpdater
	keepAlive      *KeepAliveManager
	qr             *QRLoginCoordinator
	sms            *SMSLoginCoordinator
	handler        http.Handler
	httpSrv        *http.Server
}

func NewServer(opts Options) (*Server, error) {
	if opts.ListenAddr == "" {
		opts.ListenAddr = "127.0.0.1:19234"
	}
	if opts.Gateway == nil {
		return nil, errors.New("webui: gateway is required")
	}
	if opts.Store == nil {
		return nil, errors.New("webui: profile store is required")
	}
	if _, err := ValidateListenPolicy(opts.ListenAddr, opts.AdminToken); err != nil {
		return nil, err
	}
	if opts.Version == "" {
		opts.Version = "dev"
	}
	opts.CoreVersion = NormalizeCoreVersion(opts.CoreVersion)

	stateStore := opts.StateStore
	if stateStore == nil {
		stateStore = NewStateStore(opts.ConfigBaseDir)
	}

	effectiveWebCfg := DefaultWebConfig()
	if opts.WebConfig != nil {
		effectiveWebCfg = opts.WebConfig.Normalized()
	} else {
		effectiveWebCfg.Listen = opts.ListenAddr
		effectiveWebCfg.TrustProxy = opts.TrustProxyHTTPS
	}
	if opts.TrustProxyHTTPS {
		effectiveWebCfg.TrustProxy = true
	}
	secPolicy, err := NewSecurityPolicy(effectiveWebCfg)
	if err != nil {
		return nil, fmt.Errorf("webui: invalid security policy: %w", err)
	}

	broker := NewEventBroker(50)
	logger := opts.Logger
	if logger == nil {
		lvl, _ := ParseLogLevel(stateStore.Preferences().LogLevel)
		logger = NewLogManager(opts.ConfigBaseDir, broker, lvl)
	}
	broker.SetActivityHook(func(entry ActivityEntry) {
		level := LogInfo
		if entry.ErrorCode != "" {
			level = LogError
		} else if strings.Contains(entry.Outcome, "paused") || strings.Contains(entry.Outcome, "conflict") {
			level = LogWarn
		}
		source := "webui"
		switch {
		case strings.HasPrefix(entry.Action, "keepalive"):
			source = "reconnect"
		case strings.HasPrefix(entry.Action, "login") || entry.Action == "logout" || entry.Action == "status":
			source = "core"
		case strings.HasPrefix(entry.Action, "desktop"):
			source = "desktop"
		}
		msg := entry.Action
		if entry.Outcome != "" {
			msg += " (" + entry.Outcome + ")"
		}
		if entry.ErrorCode != "" {
			msg += " [" + entry.ErrorCode + "]"
		}
		if entry.Message != "" {
			msg += ": " + entry.Message
		}
		logger.Log(level, source, msg)
	})

	desktopMode := opts.OnOpenDashboard != nil || opts.Autostart != nil || opts.Window != nil
	s := &Server{
		trendKey:       rand.Text(),
		opts:           opts,
		build:          currentBuildMetadata(opts.Version),
		auth:           newAuthManager(opts.AdminToken),
		securityPolicy: secPolicy,
		broker:         broker,
		stateStore:     stateStore,
		logger:         logger,
		selfUpdater:    NewSelfUpdater(broker, logger, desktopMode, opts.OnRequestRestart),
		keepAlive:      NewKeepAliveManager(opts.Gateway, opts.Store, broker, opts.KeepAlive, stateStore),
		qr:             NewQRLoginCoordinator(opts.Gateway, broker),
		sms:            NewSMSLoginCoordinator(opts.Gateway, broker),
	}
	s.bg = newBackgroundAuth(s)
	s.migrateHistoryAuthority()
	s.keepAlive.bg = s.bg
	s.keepAlive.initAuthorizations()
	s.logger.Logf(LogInfo, "webui", "server initialized (version=%s, core=%s, listen=%s)", opts.Version, opts.CoreVersion, opts.ListenAddr)
	s.handler = s.buildHandler()
	return s, nil
}

func (s *Server) isSecureTransport(r *http.Request) bool {
	return IsSecureCredentialTransportWithPolicy(r, s.securityPolicy)
}

func (s *Server) Logger() *LogManager {
	return s.logger
}

func (s *Server) StateStore() *StateStore {
	return s.stateStore
}

func (s *Server) Handler() http.Handler {
	return s.handler
}

func (s *Server) KeepAlive() *KeepAliveManager {
	return s.keepAlive
}

func (s *Server) Broker() *EventBroker {
	return s.broker
}

// StartAndServe starts the keep-alive loop and listens on ListenAddr until ctx
// is canceled, then shuts down gracefully.
func (s *Server) StartAndServe(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.opts.ListenAddr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", s.opts.ListenAddr, err)
	}
	return s.ServeListener(ctx, ln)
}

func (s *Server) ServeListener(ctx context.Context, ln net.Listener) error {
	defer s.closeHistory()
	watchCtx, cancelWatch := context.WithCancel(ctx)
	watchDone := make(chan struct{})
	go func() {
		defer close(watchDone)
		s.watchAuth(watchCtx)
	}()
	defer func() {
		cancelWatch()
		<-watchDone
	}()
	stopHistory := s.serveHistory(ctx)
	defer stopHistory()
	s.keepAlive.Start(ctx)
	defer s.keepAlive.Stop()

	s.httpSrv = &http.Server{
		Handler:           s.handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		if err := s.httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
		s.qr.Cancel()
		s.sms.Cancel()
		s.broker.CloseAll()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		_ = s.httpSrv.Shutdown(shutdownCtx)
		_ = s.httpSrv.Close()
		return <-errCh
	case err := <-errCh:
		return err
	}
}

func (s *Server) buildHandler() http.Handler {
	mux := http.NewServeMux()

	// Public / auth endpoints
	mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	mux.HandleFunc("GET /api/v1/auth/status", s.handleAuthStatus)
	mux.HandleFunc("POST /api/v1/auth/session", s.handleAuthSessionCreate)
	mux.HandleFunc("DELETE /api/v1/auth/session", s.handleAuthSessionDelete)

	// Protected API endpoints
	mux.Handle(historyPrefix, s.requireAuth(http.HandlerFunc(s.handleHistory)))
	mux.Handle("GET /api/v1/events", s.requireAuth(http.HandlerFunc(s.handleEvents)))
	mux.Handle("GET /api/v1/activities", s.requireAuth(http.HandlerFunc(s.handleActivities)))
	mux.Handle("GET /api/v1/status", s.requireAuth(http.HandlerFunc(s.handleStatus)))
	mux.Handle("POST /api/v1/login", s.requireAuth(http.HandlerFunc(s.handleLogin)))
	mux.Handle("GET /api/v1/login/qr/status", s.requireAuth(http.HandlerFunc(s.handleQRStatus)))
	mux.Handle("DELETE /api/v1/login/qr", s.requireAuth(http.HandlerFunc(s.handleQRCancel)))
	mux.Handle("POST /api/v1/login/sms/start", s.requireAuth(http.HandlerFunc(s.handleSMSStart)))
	mux.Handle("POST /api/v1/login/sms/captcha", s.requireAuth(http.HandlerFunc(s.handleSMSCaptcha)))
	mux.Handle("POST /api/v1/login/sms/code", s.requireAuth(http.HandlerFunc(s.handleSMSCode)))
	mux.Handle("GET /api/v1/login/sms/status", s.requireAuth(http.HandlerFunc(s.handleSMSStatus)))
	mux.Handle("DELETE /api/v1/login/sms", s.requireAuth(http.HandlerFunc(s.handleSMSCancel)))
	mux.Handle("POST /api/v1/logout", s.requireAuth(http.HandlerFunc(s.handleLogout)))
	mux.Handle("POST /api/v1/logout/all", s.requireAuth(http.HandlerFunc(s.handleLogoutAll)))

	mux.Handle("GET /api/v1/profiles", s.requireAuth(http.HandlerFunc(s.handleProfilesList)))
	mux.Handle("POST /api/v1/profiles/purpose/reset", s.requireAuth(http.HandlerFunc(s.handlePurposeReset)))
	mux.Handle("POST /api/v1/profiles/purpose", s.requireAuth(http.HandlerFunc(s.handleProfilePurpose)))
	mux.Handle("POST /api/v1/profiles", s.requireAuth(http.HandlerFunc(s.handleProfilesUpsert)))
	mux.Handle("DELETE /api/v1/profiles/{name}", s.requireAuth(http.HandlerFunc(s.handleProfilesDelete)))
	mux.Handle("POST /api/v1/profiles/{name}/default", s.requireAuth(http.HandlerFunc(s.handleProfilesSetDefault)))

	mux.Handle("POST /api/v1/dashboard/qr/start", s.requireAuth(http.HandlerFunc(s.handleDashboardQRStart)))
	mux.Handle("GET /api/v1/sessions", s.requireAuth(http.HandlerFunc(s.handleSessionsList)))
	mux.Handle("POST /api/v1/sessions", s.requireAuth(http.HandlerFunc(s.handleSessionsList)))
	mux.Handle("POST /api/v1/sessions/kick", s.requireAuth(http.HandlerFunc(s.handleSessionsKick)))
	mux.Handle("GET /api/v1/account/summary", s.requireAuth(http.HandlerFunc(s.handleAccountSummary)))
	mux.Handle("POST /api/v1/account/summary", s.requireAuth(http.HandlerFunc(s.handleAccountSummary)))
	mux.Handle("GET /api/v1/account/usage", s.requireAuth(http.HandlerFunc(s.handleAccountUsage)))
	mux.Handle("POST /api/v1/account/usage", s.requireAuth(http.HandlerFunc(s.handleAccountUsage)))
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		mux.Handle(method+" /api/v1/account/bills/history", s.requireAuth(http.HandlerFunc(s.handleBillHistory)))
	}
	mux.Handle("GET /api/v1/account/bills", s.requireAuth(http.HandlerFunc(s.handleAccountBills)))
	mux.Handle("POST /api/v1/account/bills", s.requireAuth(http.HandlerFunc(s.handleAccountBills)))
	mux.Handle("GET /api/v1/account/recharges", s.requireAuth(http.HandlerFunc(s.handleAccountRecharges)))
	mux.Handle("POST /api/v1/account/recharges", s.requireAuth(http.HandlerFunc(s.handleAccountRecharges)))
	mux.Handle("GET /api/v1/network/interfaces", s.requireAuth(http.HandlerFunc(s.handleNetworkInterfaces)))
	mux.Handle("POST /api/v1/network/scan", s.requireAuth(http.HandlerFunc(s.handleNetworkScan)))
	mux.Handle("POST /api/v1/update/preview", s.requireAuth(http.HandlerFunc(s.handleDevPreview)))
	mux.Handle("GET /api/v1/update/check", s.requireAuth(http.HandlerFunc(s.handleUpdateCheck)))
	mux.Handle("GET /api/v1/update/changelog", s.requireAuth(http.HandlerFunc(s.handleUpdateChangelog)))
	mux.Handle("POST /api/v1/update/changelog/seen", s.requireAuth(http.HandlerFunc(s.handleUpdateChangelogSeen)))
	mux.Handle("GET /api/v1/update/status", s.requireAuth(http.HandlerFunc(s.handleUpdateStatus)))
	mux.Handle("POST /api/v1/update/apply", s.requireAuth(http.HandlerFunc(s.handleUpdateApply)))

	mux.Handle("GET /api/v1/preferences", s.requireAuth(http.HandlerFunc(s.handlePreferencesGet)))
	mux.Handle("PUT /api/v1/preferences", s.requireAuth(http.HandlerFunc(s.handlePreferencesPut)))

	mux.Handle("GET /api/v1/keepalive", s.requireAuth(http.HandlerFunc(s.handleKeepAliveGet)))
	mux.Handle("PUT /api/v1/keepalive", s.requireAuth(http.HandlerFunc(s.handleKeepAlivePut)))
	mux.Handle("POST /api/v1/keepalive/rules", s.requireAuth(http.HandlerFunc(s.handleKeepAliveRuleUpsert)))
	mux.Handle("DELETE /api/v1/keepalive/rules/{id}", s.requireAuth(http.HandlerFunc(s.handleKeepAliveRuleDelete)))
	mux.Handle("POST /api/v1/keepalive/toggle-all", s.requireAuth(http.HandlerFunc(s.handleKeepAliveToggleAll)))
	mux.Handle("POST /api/v1/keepalive/trigger", s.requireAuth(http.HandlerFunc(s.handleKeepAliveTrigger)))
	mux.Handle("POST /api/v1/desktop/open-dashboard", s.requireAuth(http.HandlerFunc(s.handleDesktopOpenDashboard)))
	mux.Handle("POST /api/v1/desktop/open-help", s.requireAuth(http.HandlerFunc(s.handleDesktopOpenHelp)))
	mux.Handle("POST /api/v1/desktop/open-path", s.requireAuth(http.HandlerFunc(s.handleDesktopOpenPath)))
	mux.Handle("GET /api/v1/desktop/autostart", s.requireAuth(http.HandlerFunc(s.handleDesktopAutostartGet)))
	mux.Handle("PUT /api/v1/desktop/autostart", s.requireAuth(http.HandlerFunc(s.handleDesktopAutostartPut)))
	mux.Handle("GET /api/v1/desktop/tray-mode", s.requireAuth(http.HandlerFunc(s.handleDesktopTrayModeGet)))
	mux.Handle("PUT /api/v1/desktop/tray-mode", s.requireAuth(http.HandlerFunc(s.handleDesktopTrayModePut)))
	mux.Handle("POST /api/v1/desktop/window", s.requireAuth(http.HandlerFunc(s.handleDesktopWindow)))

	mux.Handle("GET /api/v1/system/info", s.requireAuth(http.HandlerFunc(s.handleSystemInfo)))
	mux.Handle("GET /api/v1/system/web-config", s.requireAuth(http.HandlerFunc(s.handleWebConfigGet)))
	mux.Handle("PUT /api/v1/system/web-config", s.requireAuth(http.HandlerFunc(s.handleWebConfigPut)))
	mux.Handle("GET /api/v1/system/backup", s.requireAuth(http.HandlerFunc(s.handleSystemBackup)))
	mux.Handle("POST /api/v1/system/restore", s.requireAuth(http.HandlerFunc(s.handleSystemRestore)))
	mux.Handle("GET /api/v1/system/diagnostics", s.requireAuth(http.HandlerFunc(s.handleSystemDiagnostics)))

	mux.Handle("GET /api/v1/logs", s.requireAuth(http.HandlerFunc(s.handleLogsGet)))
	mux.Handle("POST /api/v1/logs/recording", s.requireAuth(http.HandlerFunc(s.handleLogsRecording)))
	mux.Handle("PUT /api/v1/logs/level", s.requireAuth(http.HandlerFunc(s.handleLogsLevel)))
	mux.Handle("DELETE /api/v1/logs", s.requireAuth(http.HandlerFunc(s.handleLogsClear)))
	mux.Handle("GET /api/v1/logs/download", s.requireAuth(http.HandlerFunc(s.handleLogsDownload)))

	// SPA static assets fallback
	mux.Handle("/", spaFileHandler())

	return s.securityHeadersMiddleware(mux)
}

func (s *Server) securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if s.securityPolicy.ClickjackingEnabled() {
			w.Header().Set("X-Frame-Options", "DENY")
			w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'")
		} else {
			w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'")
		}

		if !verifySameOriginWithPolicy(r, s.securityPolicy) {
			writeErrorJSON(w, http.StatusForbidden, "forbidden", "跨站/反代来源校验未通过（cross-origin mutating request rejected）：若通过极空间/Nginx 等反向代理访问，请在环境变量设置 IPGW_WEB_TRUST_PROXY=true，或在 ipgw-web.yaml 中开启 trust_proxy / 配置 allowed_origins", false)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.auth.isAuthenticated(r) {
			writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "authentication required", false)
			return
		}
		next.ServeHTTP(w, r)
	})
}
