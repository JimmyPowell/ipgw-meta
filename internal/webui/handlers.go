package webui

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

const maxJSONBodyBytes = 64 << 10

type apiEnvelope struct {
	OK    bool          `json:"ok"`
	Data  any           `json:"data,omitempty"`
	Error *apiErrorBody `json:"error,omitempty"`
}

type apiErrorBody struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable,omitempty"`
	Succeeded int    `json:"succeeded,omitempty"` // Completed device removals before a batch error.
}

func writeOKJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(apiEnvelope{OK: true, Data: data})
}

func writeErrorJSON(w http.ResponseWriter, status int, code, message string, retryable bool) {
	writeAPIError(w, status, apiErrorBody{Code: code, Message: message, Retryable: retryable})
}

func writeAPIError(w http.ResponseWriter, status int, body apiErrorBody) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(apiEnvelope{OK: false, Error: &body})
}

func decodeJSONBody(r *http.Request, dst any) error {
	if r.Body == nil {
		return io.EOF
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, maxJSONBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.New("unexpected trailing JSON content")
	}
	return nil
}

func classifyError(err error) (code, msg string) {
	if err == nil {
		return "", ""
	}
	var sdkErr *ipgw.Error
	if errors.As(err, &sdkErr) {
		msg = sdkErr.Message
		if msg == "" {
			msg = string(sdkErr.Code)
		}
		return string(sdkErr.Code), msg
	}
	if errors.Is(err, context.Canceled) {
		return "canceled", "operation canceled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return string(ipgw.CodeNetwork), "request timed out"
	}
	return string(ipgw.CodeInternal), "internal error"
}

func httpStatusForError(err error) (int, string, string, bool) {
	var sdkErr *ipgw.Error
	if errors.As(err, &sdkErr) {
		status := http.StatusInternalServerError
		switch sdkErr.Code {
		case ipgw.CodeInvalidArgument, ipgw.CodeConfig, ipgw.CodeUnsupported:
			status = http.StatusBadRequest
		case ipgw.CodeAuthentication:
			status = http.StatusUnauthorized
		case ipgw.CodeSessionConflict:
			status = http.StatusConflict
		case ipgw.CodeInteractionRequired:
			status = http.StatusPreconditionRequired
		case ipgw.CodeNetwork, ipgw.CodeProtocolChanged:
			status = http.StatusBadGateway
		}
		msg := sdkErr.Message
		if msg == "" {
			msg = string(sdkErr.Code)
		}
		return status, string(sdkErr.Code), msg, sdkErr.Retryable
	}
	code, msg := classifyError(err)
	if code == string(ipgw.CodeNetwork) {
		return http.StatusGatewayTimeout, code, msg, true
	}
	return http.StatusInternalServerError, code, msg, false
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeOKJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"version": s.opts.Version,
	})
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	status := map[string]any{
		"auth_required":               s.auth.required(),
		"authenticated":               s.auth.isAuthenticated(r),
		"secure_credential_transport": s.isSecureTransport(r),
		"desktop_mode":                s.opts.Window != nil,
		"keyring_sync":                s.bg.desktopKeyring,
		"dev_version":                 DevUIVersion,
		"history_intro":               isHistoryIntro(s.opts.Version),
		"version":                     s.opts.Version,
		"core_version":                s.opts.CoreVersion,
	}
	if s.build.source {
		status["source_build"] = true
		if s.build.revision != "" {
			status["build_revision"] = s.build.revision
		}
	}
	writeOKJSON(w, http.StatusOK, status)
}

func (s *Server) handleAuthSessionCreate(w http.ResponseWriter, r *http.Request) {
	if !s.auth.required() {
		writeOKJSON(w, http.StatusOK, map[string]any{"authenticated": true})
		return
	}
	var req struct {
		Token string `json:"token"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "invalid JSON request body", false)
		return
	}
	if !s.auth.verifyToken(strings.TrimSpace(req.Token)) {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "invalid admin token", false)
		return
	}
	sessionID, err := s.auth.createSession()
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "internal", "failed to create session", false)
		return
	}
	secureCookie := r.TLS != nil || (s.securityPolicy.isTrustedProxyRequest(r) && extractForwardedProto(r) == "https")
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    sessionID,
		Path:     "/",
		HttpOnly: true,
		Secure:   secureCookie,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(sessionTTL.Seconds()),
	})
	writeOKJSON(w, http.StatusOK, map[string]any{"authenticated": true})
}

func (s *Server) handleAuthSessionDelete(w http.ResponseWriter, r *http.Request) {
	if s.auth.isAuthenticated(r) {
		// Revocation must still complete if local storage is unavailable.
		_ = s.releaseWindow(windowID(r))
	}
	if c, err := r.Cookie(sessionCookieName); err == nil {
		s.auth.deleteSession(c.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})
	writeOKJSON(w, http.StatusOK, map[string]any{"authenticated": false})
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErrorJSON(w, http.StatusInternalServerError, "internal", "streaming unsupported", false)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ch, cancel := s.broker.Subscribe()
	defer cancel()

	// Subscribe before taking snapshots so reconnecting windows also receive live changes.
	send := func(ev Event) bool {
		payload, err := marshalSSE(ev)
		if err != nil {
			return true
		}
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Type, payload); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	if !send(Event{Type: EventKeepAlive, Timestamp: time.Now().UTC(), Data: s.keepAlive.Snapshot()}) {
		return
	}
	if !send(Event{Type: EventQRStatus, Timestamp: time.Now().UTC(), Data: s.qr.Status()}) {
		return
	}
	if s.opts.Window != nil && !send(Event{Type: EventPreferences, Timestamp: time.Now().UTC(), Data: s.stateStore.Preferences()}) {
		return
	}

	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			if _, err := fmt.Fprint(w, ": heartbeat\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case ev, ok := <-ch:
			if !ok {
				return
			}
			if ev.Type == EventPreferences {
				// A queued update may precede the initial snapshot. Send current state.
				ev.Data = s.stateStore.Preferences()
			}
			if !send(ev) {
				return
			}
		}
	}
}

func (s *Server) handleActivities(w http.ResponseWriter, _ *http.Request) {
	writeOKJSON(w, http.StatusOK, map[string]any{
		"activities": s.broker.Activities(),
	})
}

func isNetworkProbeError(err error) bool {
	if err == nil {
		return false
	}
	var sdkErr *ipgw.Error
	if errors.As(err, &sdkErr) {
		return sdkErr.Code == ipgw.CodeNetwork
	}
	return errors.Is(err, context.DeadlineExceeded)
}

func (s *Server) probeStatusPayload(ctx context.Context, opts app.RequestOptions) (StatusPayload, error) {
	if opts.BindIP == "" && !HasActiveLocalIPv4() {
		return StatusPayload{
			Status: ipgw.Status{
				Network:    ipgw.NetworkUnreachable,
				Session:    ipgw.SessionUnknown,
				ObservedAt: time.Now().UTC(),
			},
			LocalNetwork: LocalNetworkNone,
		}, nil
	}
	status, err := s.opts.Gateway.Status(ctx, opts)
	if err != nil {
		if isNetworkProbeError(err) {
			return StatusPayload{
				Status: ipgw.Status{
					Network:    ipgw.NetworkUnreachable,
					Session:    ipgw.SessionUnknown,
					ObservedAt: time.Now().UTC(),
				},
				LocalNetwork: LocalNetworkState(),
			}, nil
		}
		return StatusPayload{}, err
	}
	return StatusPayload{
		Status:       status,
		LocalNetwork: LocalNetworkAvailable,
	}, nil
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	opts := statusLogoutOptions(r.URL.Query().Get("profile"), r.URL.Query().Get("bind_ip"))
	payload, err := s.probeStatusPayload(r.Context(), opts)
	if err != nil {
		st, code, msg, retryable := httpStatusForError(err)
		writeErrorJSON(w, st, code, msg, retryable)
		return
	}
	// The initiating window applies its HTTP response in request order. Tag
	// its SSE echo so it cannot bypass that check. Other consumers still see it.
	event := payload
	if id, err := strconv.ParseUint(r.Header.Get("X-Status-Window"), 10, 32); err == nil {
		event.ProbeWindow = uint32(id)
	}
	s.broker.Publish(EventStatus, event)
	writeOKJSON(w, http.StatusOK, payload)
}

func statusLogoutOptions(profile, bindIP string) app.RequestOptions {
	opts := app.RequestOptions{
		Profile: strings.TrimSpace(profile),
		BindIP:  strings.TrimSpace(bindIP),
	}
	switch {
	case opts.BindIP != "":
		opts.BindPolicy = app.BindExplicitIP
	case opts.Profile == "":
		opts.BindPolicy = app.BindDefaultRoute
	}
	return opts
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Profile          string `json:"profile"`
		ExpectedUsername string `json:"expected_username,omitempty"`
		Method           string `json:"method"`
		QRProvider       string `json:"qr_provider,omitempty"`
		ForceRefresh     bool   `json:"force_refresh,omitempty"`
		Switch           bool   `json:"switch"`
		BindIP           string `json:"bind_ip"`
		Password         string `json:"password,omitempty"`
	}
	if err := decodeJSONBody(r, &req); err != nil && !errors.Is(err, io.EOF) {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "invalid JSON request body", false)
		return
	}

	// SEC-TRANSPORT-001 guard: reject raw password submission over non-loopback plaintext HTTP.
	if req.Password != "" && !s.isSecureTransport(r) {
		writeErrorJSON(w, http.StatusForbidden, "insecure_transport", "submitting credentials over plaintext non-loopback HTTP is forbidden; use a pre-configured profile, QR login, or HTTPS", false)
		return
	}

	method, err := parseAuthMethod(req.Method)
	if err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", err.Error(), false)
		return
	}
	qrProvider, err := parseQRProvider(req.QRProvider)
	if err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", err.Error(), false)
		return
	}

	loginOpts := app.LoginOptions{
		RequestOptions: app.RequestOptions{
			Profile: strings.TrimSpace(req.Profile),
			BindIP:  strings.TrimSpace(req.BindIP),
		},
		ExpectedUsername: strings.TrimSpace(req.ExpectedUsername),
		Switch:           req.Switch,
		Method:           method,
		QRProvider:       qrProvider,
	}
	if req.Password != "" {
		pw := req.Password
		loginOpts.Credentials = ipgw.CredentialProviderFunc(func(context.Context, ipgw.CredentialRequest) (ipgw.Credential, error) {
			return ipgw.Credential{Password: pw}, nil
		})
	}

	if method == ipgw.AuthMethodTerminalQR {
		qrStatus, startErr := s.qr.StartWithOptions(context.Background(), loginOpts, req.ForceRefresh)
		if startErr != nil {
			st, code, msg, retryable := httpStatusForError(startErr)
			writeErrorJSON(w, st, code, msg, retryable)
			return
		}
		writeOKJSON(w, http.StatusAccepted, qrStatus)
		return
	}

	source, err := s.checkLoginPurpose(&loginOpts)
	if err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "config", err.Error(), false)
		return
	}
	res, err := s.opts.Gateway.Login(r.Context(), loginOpts)
	if err != nil {
		if source != nil {
			s.bg.recordFailure(source.name, source.profile, err, source.binding)
		}
		st, code, msg, retryable := httpStatusForError(err)
		s.broker.RecordActivity("login", "failed", code, msg)
		writeErrorJSON(w, st, code, msg, retryable)
		return
	}
	s.broker.Publish(EventStatus, res.Status)
	if res.Outcome != ipgw.LoginAlreadyOnline {
		s.broker.RecordActivity("login", string(res.Outcome), "", "gateway login succeeded")
	}
	writeOKJSON(w, http.StatusOK, res)
}

func (s *Server) handleQRStatus(w http.ResponseWriter, _ *http.Request) {
	writeOKJSON(w, http.StatusOK, s.qr.Status())
}

func (s *Server) handleQRCancel(w http.ResponseWriter, _ *http.Request) {
	writeOKJSON(w, http.StatusOK, s.qr.Cancel())
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Profile string `json:"profile"`
		BindIP  string `json:"bind_ip"`
	}
	if err := decodeJSONBody(r, &req); err != nil && !errors.Is(err, io.EOF) {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "invalid JSON request body", false)
		return
	}
	res, err := s.opts.Gateway.Logout(r.Context(), statusLogoutOptions(req.Profile, req.BindIP))
	if err != nil {
		st, code, msg, retryable := httpStatusForError(err)
		s.broker.RecordActivity("logout", "failed", code, msg)
		writeErrorJSON(w, st, code, msg, retryable)
		return
	}
	s.broker.Publish(EventStatus, res.Status)
	s.broker.RecordActivity("logout", string(res.Outcome), "", "gateway logout completed")
	writeOKJSON(w, http.StatusOK, res)
}

type logoutAllItem struct {
	InterfaceName string        `json:"interface_name"`
	BindIP        string        `json:"bind_ip,omitempty"`
	Outcome       string        `json:"outcome,omitempty"`
	Error         *apiErrorBody `json:"error,omitempty"`
}

func (s *Server) handleLogoutAll(w http.ResponseWriter, r *http.Request) {
	ifaces, ifaceErr := s.opts.Gateway.ListInterfaces(r.Context())

	type target struct {
		name   string
		bindIP string
	}
	var targets []target
	seen := make(map[string]struct{})
	if ifaceErr == nil {
		for _, iface := range ifaces {
			if !iface.IP.IsValid() {
				continue
			}
			ip := strings.TrimSpace(iface.IP.String())
			if ip == "" {
				continue
			}
			if _, ok := seen[ip]; ok {
				continue
			}
			seen[ip] = struct{}{}
			targets = append(targets, target{name: iface.Name, bindIP: ip})
		}
	}
	if len(targets) == 0 {
		targets = append(targets, target{name: "默认路由", bindIP: ""})
	}

	results := make([]logoutAllItem, 0, len(targets))
	succeeded := 0
	failed := 0
	for _, tgt := range targets {
		res, err := s.opts.Gateway.Logout(r.Context(), statusLogoutOptions("", tgt.bindIP))
		if err != nil {
			failed++
			_, code, msg, retryable := httpStatusForError(err)
			results = append(results, logoutAllItem{
				InterfaceName: tgt.name,
				BindIP:        tgt.bindIP,
				Error: &apiErrorBody{
					Code:      code,
					Message:   msg,
					Retryable: retryable,
				},
			})
			continue
		}
		succeeded++
		results = append(results, logoutAllItem{
			InterfaceName: tgt.name,
			BindIP:        tgt.bindIP,
			Outcome:       string(res.Outcome),
		})
	}

	probeCtx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	statusPayload, probeErr := s.probeStatusPayload(probeCtx, app.RequestOptions{BindPolicy: app.BindDefaultRoute})
	cancel()
	if probeErr == nil {
		s.broker.Publish(EventStatus, statusPayload)
	}

	outcome := "ok"
	if succeeded == 0 && failed > 0 {
		outcome = "failed"
	} else if failed > 0 {
		outcome = "partial"
	}
	s.broker.RecordActivity("logout_all", outcome, "", fmt.Sprintf("all-interface logout: %d/%d succeeded", succeeded, len(targets)))

	resp := map[string]any{
		"total":     len(targets),
		"succeeded": succeeded,
		"failed":    failed,
		"results":   results,
	}
	if probeErr == nil {
		resp["status"] = statusPayload
	}
	writeOKJSON(w, http.StatusOK, resp)
}

type listedProfile struct {
	profileItem
	Purpose     string `json:"purpose"`
	Binding     string `json:"binding,omitempty"`
	KeyringSync bool   `json:"keyring_sync"`
	Unavailable bool   `json:"purpose_unavailable,omitempty"`
}

type profileItem struct {
	Name       string               `json:"name"`
	Username   string               `json:"username"`
	Credential config.CredentialRef `json:"credential"`
	BindIP     string               `json:"bind_ip,omitempty"`
	Switch     config.SwitchPolicy  `json:"switch,omitempty"`
	QRProvider config.QRProvider    `json:"qr_provider,omitempty"`
	IsDefault  bool                 `json:"is_default"`
}

func (s *Server) handleProfilesList(w http.ResponseWriter, _ *http.Request) {
	cfg, _, err := s.opts.Store.Load()
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "config", "failed to load profile configuration", false)
		return
	}
	names := make([]string, 0, len(cfg.Profiles))
	for name := range cfg.Profiles {
		names = append(names, name)
	}
	sort.Strings(names)

	var ledger authLedger
	e := s.bg.transact(false, func(d *authLedger) error { ledger = *d; return nil })
	if e != nil {
		ledger = authLedger{}
	}
	items := make([]listedProfile, 0, len(names))
	for _, name := range names {
		p := cfg.Profiles[name]
		snap := ledger.snapshot(name, p)
		if e != nil {
			snap.Binding = ""
		}
		items = append(items, listedProfile{Purpose: snap.Purpose, Binding: snap.Binding, KeyringSync: s.bg.desktopKeyring, Unavailable: e != nil, profileItem: profileItem{
			Name:       name,
			Username:   p.Username,
			Credential: p.Credential,
			BindIP:     p.Network.BindIP,
			Switch:     p.Switch,
			QRProvider: p.QRProvider,
			IsDefault:  name == cfg.DefaultProfile,
		}})
	}
	result := map[string]any{"default_profile": cfg.DefaultProfile, "profiles": items}
	if e != nil {
		recovery, _ := s.bg.recoverLedger("")
		if recovery.State == "" {
			recovery.State = "unavailable"
		}
		result["auth_recovery"] = recovery
	}
	writeOKJSON(w, http.StatusOK, result)
}

func (s *Server) handleProfilesUpsert(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name           string                    `json:"name"`
		Username       string                    `json:"username"`
		Provider       config.CredentialProvider `json:"provider"`
		Reference      string                    `json:"reference"`
		Secret         string                    `json:"secret,omitempty"`
		BindIP         string                    `json:"bind_ip"`
		Switch         config.SwitchPolicy       `json:"switch"`
		QRProvider     config.QRProvider         `json:"qr_provider,omitempty"`
		SetDefault     bool                      `json:"set_default"`
		CreateOnly     bool                      `json:"create_only,omitempty"`
		DefaultIfFirst bool                      `json:"default_if_first,omitempty"`
		Purpose        string                    `json:"purpose,omitempty"`
		Binding        string                    `json:"binding,omitempty"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "invalid JSON request body", false)
		return
	}

	if req.Secret != "" && !s.isSecureTransport(r) {
		writeErrorJSON(w, http.StatusForbidden, "insecure_transport", "saving credentials over plaintext non-loopback HTTP is forbidden; use loopback, HTTPS, or CLI", false)
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "profile name is required", false)
		return
	}

	keyringSecret := req.Provider == config.ProviderKeyring && req.Secret != ""
	fileSecret := req.Provider == config.ProviderFile && req.Secret != ""
	if req.Secret != "" && !keyringSecret && !fileSecret {
		writeErrorJSON(w, http.StatusBadRequest, "config", "saving a secret is only supported for keyring or file providers", false)
		return
	}

	cfg, _, err := s.opts.Store.Load()
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "config", "failed to load profile configuration", false)
		return
	}
	before, exists := cfg.Profiles[name]
	if req.Purpose != "" && (!validPurpose(req.Purpose) || req.Provider == config.ProviderPrompt && req.Purpose != "unknown") {
		writeErrorJSON(w, 400, "invalid_argument", "凭据用途不适用于此配置", false)
		return
	}
	previousPurpose := "unknown"
	if req.Purpose != "" || req.Binding != "" {
		snap, e := s.bg.snapshot(name, before)
		previousPurpose = snap.Purpose
		if e != nil || req.Binding != "" && snap.Binding != req.Binding {
			writeErrorJSON(w, 409, "config", "用途记录不可用或来源已变更，请刷新后重试", false)
			return
		}
	}
	if req.CreateOnly && exists {
		writeErrorJSON(w, http.StatusConflict, "config", "配置名已存在，请换个名称。原配置未更改。", false)
		return
	}
	profile := config.Profile{
		Username: strings.TrimSpace(req.Username),
		Credential: config.CredentialRef{
			Provider:  req.Provider,
			Reference: strings.TrimSpace(req.Reference),
		},
		Network:    config.Network{BindIP: strings.TrimSpace(req.BindIP)},
		Switch:     req.Switch,
		QRProvider: req.QRProvider,
	}
	var provisioned string
	prepare := func(existing config.Profile) (config.Profile, error) {
		if exists && existing != before {
			return config.Profile{}, errAuthorizationChanged
		}
		next := profile
		switch {
		case keyringSecret:
			ref, err := config.NewOpaqueKeyringReference("profile-")
			if err != nil {
				return config.Profile{}, err
			}
			next.Credential.Reference = ref
		case exists && req.Provider == config.ProviderKeyring && existing.Credential.Provider == req.Provider && next.Credential.Reference == "":
			next.Credential.Reference = existing.Credential.Reference
		case fileSecret:
			if req.Reference != "" && !filepath.IsLocal(req.Reference) {
				return config.Profile{}, errors.New("请使用相对路径")
			}
			next.Credential.Reference = filepath.Join("secrets", rand.Text()+".secret")
		}

		candidate := config.Default()
		candidate.Profiles[name] = next
		if err := candidate.Validate(); err != nil {
			return config.Profile{}, err
		}
		if fileSecret {
			ref, err := s.provisionProfileSecret(next.Credential.Reference, req.Secret)
			if err != nil {
				return config.Profile{}, err
			}
			next.Credential.Reference = ref
			provisioned = filepath.Join(s.opts.ConfigBaseDir, ref)
		}
		return next, nil
	}

	providerOpts := config.ProviderOptions{Keyring: s.opts.Keyring}
	store, coreStore := s.opts.Store.(*config.Store)
	var cleanupWarning bool
	var saved config.Profile
	switch {
	case coreStore && exists:
		var result config.ProfileCommitResult
		result, err = config.CommitProfileEdit(store, name, prepare, req.SetDefault, keyringSecret, req.Secret, providerOpts)
		saved = result.Profile
		cleanupWarning = result.CleanupWarning != ""
	default:
		// Keep reference-only and provisioned adds on the same default policy.
		var shared bool
		var previous config.CredentialRef
		keyringStored := false
		err = s.opts.Store.Update(func(cfg *config.Config) error {
			existing, stillExists := cfg.Profiles[name]
			if stillExists != exists {
				return fmt.Errorf("profile %q changed while saving; retry the request", name)
			}
			next, err := prepare(existing)
			if err != nil {
				return err
			}
			candidate := *cfg
			candidate.Profiles = maps.Clone(cfg.Profiles)
			if candidate.Profiles == nil {
				candidate.Profiles = make(map[string]config.Profile)
			}
			candidate.Profiles[name] = next
			if req.SetDefault || (!exists && candidate.DefaultProfile == "" && (!req.CreateOnly || req.DefaultIfFirst && len(cfg.Profiles) == 0)) {
				candidate.DefaultProfile = name
			}
			if err := candidate.Validate(); err != nil {
				return err
			}
			if keyringSecret {
				if err := config.SetFreshKeyringPassword(next.Credential, req.Secret, providerOpts); err != nil {
					return err
				}
				keyringStored = true
			}
			saved = next
			previous = existing.Credential
			for _, p := range candidate.Profiles {
				if p.Credential == previous {
					shared = true
				}
			}
			*cfg = candidate
			return nil
		})
		if err != nil {
			err = config.ResolveProfileCommitError(saved.Credential, keyringStored, err, providerOpts)
		} else if !shared && keyringStored && previous.Provider == config.ProviderKeyring &&
			previous.Reference != "" && previous.Reference != saved.Credential.Reference {
			cleanupWarning = config.DeleteKeyringPassword(previous, providerOpts) != nil
		}
	}
	if err != nil {
		if errors.Is(err, config.ErrConfigPublishedDurabilityUnknown) {
			writeErrorJSON(w, 500, "commit_uncertain", "配置可能已保存，请刷新核对后再操作", false)
			return
		}
		if provisioned != "" {
			_ = os.Remove(provisioned)
		}
		if errors.Is(err, errAuthorizationChanged) {
			writeErrorJSON(w, 409, "config", "配置已变化，请刷新核对后重试", false)
			return
		}
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", err.Error(), false)
		return
	}
	result := map[string]any{"name": name, "reference": saved.Credential.Reference}
	if cleanupWarning || (exists && before.Credential.Provider == config.ProviderFile && before.Credential != saved.Credential) {
		result["cleanup_warning"] = true
	}
	changed := exists && sourceID(name, before) != sourceID(name, saved)
	if !exists || req.Purpose != "" || changed || req.Secret != "" {
		purpose := req.Purpose
		if purpose == "" {
			purpose = "unknown"
		}
		if e := s.bg.declare(name, saved, purpose, !exists || changed || req.Secret != ""); e != nil {
			s.profileImpact(name, before.Username, result)
			writeErrorJSON(w, 500, "purpose_save_failed", "配置已保存，凭据用途保存失败。请检查本机用途记录后重新确认。", false)
			return
		}
	}
	user := saved.Username
	if exists {
		user = before.Username
	}
	if !exists || changed || req.Secret != "" || saved.Network.BindIP != before.Network.BindIP ||
		(req.Purpose != "" && req.Purpose != previousPurpose) {
		s.profileImpact(name, user, result)
	} else {
		// Preferences have no effect on authorization. A change of default
		// can still affect rules which follow it.
		if req.SetDefault && s.keepAlive.refreshAuth() {
			result["reconnect_paused"] = true
		}
		s.broker.Publish("history_changed", map[string]bool{"profiles": true})
	}
	s.broker.RecordActivity("profile_upsert", "ok", "", "profile saved: "+name)
	writeOKJSON(w, http.StatusOK, result)
}

func (s *Server) handleProfilesDelete(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.PathValue("name"))
	if name == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "profile name is required", false)
		return
	}
	successor := strings.TrimSpace(r.URL.Query().Get("successor"))
	var account string
	if err := s.opts.Store.Update(func(cfg *config.Config) error {
		profile, ok := cfg.Profiles[name]
		if !ok {
			return fmt.Errorf("profile %q does not exist", name)
		}
		if successor != "" {
			if _, ok := cfg.Profiles[successor]; !ok || successor == name || cfg.DefaultProfile != name {
				return errors.New("默认配置或接替配置已变化，请刷新后重试")
			}
		}
		account = accountKey(profile.Username)
		delete(cfg.Profiles, name)
		if cfg.DefaultProfile == name {
			cfg.DefaultProfile = successor
		}
		return cfg.Validate()
	}); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", err.Error(), false)
		return
	}
	_ = s.bg.forget(name)
	state := s.reconcileProfiles(account, name)
	result := map[string]any{"deleted": name}
	if s.keepAlive.refreshAuth() {
		result["reconnect_paused"] = true
	}
	if state != "" {
		result["history_account"] = account
		result["history_sync"] = state
	}
	s.broker.RecordActivity("profile_delete", "ok", "", "profile removed: "+name)
	writeOKJSON(w, http.StatusOK, result)
}

func (s *Server) handleProfilesSetDefault(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.PathValue("name"))
	if name == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "profile name is required", false)
		return
	}
	if err := s.opts.Store.Update(func(cfg *config.Config) error {
		if _, ok := cfg.Profiles[name]; !ok {
			return fmt.Errorf("profile %q does not exist", name)
		}
		cfg.DefaultProfile = name
		return cfg.Validate()
	}); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", err.Error(), false)
		return
	}
	s.broker.RecordActivity("profile_default", "ok", "", "default profile switched: "+name)
	result := map[string]any{"default_profile": name}
	if s.keepAlive.refreshAuth() {
		result["reconnect_paused"] = true
	}
	writeOKJSON(w, http.StatusOK, result)
}

func (s *Server) dashboardOptionsFromRequest(r *http.Request) (dashboardRequest, int, string, string) {
	opts := dashboardRequest{automatic: r.URL.Query().Get("automatic") == "true", DashboardOptions: app.DashboardOptions{
		RequestOptions: app.RequestOptions{
			Profile: strings.TrimSpace(r.URL.Query().Get("profile")),
			BindIP:  strings.TrimSpace(r.URL.Query().Get("bind_ip")),
		},
		Method: ipgw.AuthMethodPassword,
	}}
	if r.Method == http.MethodPost {
		var req struct {
			Automatic bool   `json:"automatic,omitempty"`
			Profile   string `json:"profile"`
			BindIP    string `json:"bind_ip"`
			Password  string `json:"password,omitempty"`
		}
		if err := decodeJSONBody(r, &req); err != nil && !errors.Is(err, io.EOF) {
			return opts, http.StatusBadRequest, "invalid_argument", "invalid JSON request body"
		}
		opts.automatic = opts.automatic || req.Automatic
		if req.Password != "" && !s.isSecureTransport(r) {
			return opts, http.StatusForbidden, "insecure_transport", "submitting credentials over plaintext non-loopback HTTP is forbidden"
		}
		if strings.TrimSpace(req.Profile) != "" {
			opts.Profile = strings.TrimSpace(req.Profile)
		}
		if strings.TrimSpace(req.BindIP) != "" {
			opts.BindIP = strings.TrimSpace(req.BindIP)
		}
		if req.Password != "" {
			pw := req.Password
			opts.Credentials = ipgw.CredentialProviderFunc(func(context.Context, ipgw.CredentialRequest) (ipgw.Credential, error) {
				return ipgw.Credential{Password: pw}, nil
			})
		}
	}
	return opts, 0, "", ""
}

func (s *Server) handleSessionsList(w http.ResponseWriter, r *http.Request) {
	opts, errStatus, errCode, errMsg := s.dashboardOptionsFromRequest(r)
	if errStatus != 0 {
		writeErrorJSON(w, errStatus, errCode, errMsg, false)
		return
	}
	dash, err := s.openUIDashboard(r.Context(), opts)
	if err != nil {
		st, code, msg, retryable := httpStatusForError(err)
		writeErrorJSON(w, st, code, msg, retryable)
		return
	}
	defer dash.Close()

	sessions, err := dash.ListSessions(r.Context())
	if err != nil {
		st, code, msg, retryable := httpStatusForError(err)
		writeErrorJSON(w, st, code, msg, retryable)
		return
	}
	writeOKJSON(w, http.StatusOK, map[string]any{"sessions": sessions})
}

func (s *Server) handleSessionsKick(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Profile  string   `json:"profile"`
		BindIP   string   `json:"bind_ip"`
		IDs      []string `json:"ids"`
		All      bool     `json:"all"`
		Confirm  bool     `json:"confirm"`
		Password string   `json:"password,omitempty"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "invalid JSON request body", false)
		return
	}
	if req.Password != "" && !s.isSecureTransport(r) {
		writeErrorJSON(w, http.StatusForbidden, "insecure_transport", "submitting credentials over plaintext non-loopback HTTP is forbidden", false)
		return
	}
	if req.All && len(req.IDs) > 0 {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "cannot combine ids and all", false)
		return
	}
	if !req.All && len(req.IDs) == 0 {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "specify session ids or all=true", false)
		return
	}
	if req.All && !req.Confirm {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "kicking all sessions requires confirm=true", false)
		return
	}

	dashOpts := app.DashboardOptions{
		RequestOptions: app.RequestOptions{
			Profile: strings.TrimSpace(req.Profile),
			BindIP:  strings.TrimSpace(req.BindIP),
		},
		Method: ipgw.AuthMethodPassword,
	}
	if req.Password != "" {
		pw := req.Password
		dashOpts.Credentials = ipgw.CredentialProviderFunc(func(context.Context, ipgw.CredentialRequest) (ipgw.Credential, error) {
			return ipgw.Credential{Password: pw}, nil
		})
	}

	dash, err := s.openUIDashboard(r.Context(), dashboardRequest{DashboardOptions: dashOpts})
	if err != nil {
		st, code, msg, retryable := httpStatusForError(err)
		writeErrorJSON(w, st, code, msg, retryable)
		return
	}
	defer dash.Close()

	var result ipgw.SessionKickResult
	if req.All {
		result, err = dash.KickAllSessions(r.Context())
	} else {
		result, err = dash.KickSessions(r.Context(), req.IDs)
	}
	if err != nil {
		// The SDK can return both completed removals and the first error.
		st, code, msg, retryable := httpStatusForError(err)
		writeAPIError(w, st, apiErrorBody{
			Code: code, Message: msg, Retryable: retryable, Succeeded: result.Succeeded,
		})
		return
	}
	s.broker.RecordActivity("session_kick", "ok", "", fmt.Sprintf("kicked %d session(s) (%d failed)", result.Succeeded, result.Failed))
	writeOKJSON(w, http.StatusOK, result)
}

func (s *Server) handleAccountSummary(w http.ResponseWriter, r *http.Request) {
	opts, errStatus, errCode, errMsg := s.dashboardOptionsFromRequest(r)
	if errStatus != 0 {
		writeErrorJSON(w, errStatus, errCode, errMsg, false)
		return
	}
	capture := s.prepareCapture(r, opts.Profile)
	dash, err := s.openUIDashboard(r.Context(), opts)
	if err != nil {
		st, code, msg, retryable := httpStatusForError(err)
		writeErrorJSON(w, st, code, msg, retryable)
		return
	}
	defer dash.Close()

	summary, err := dash.AccountSummary(r.Context())
	if err != nil {
		st, code, msg, retryable := httpStatusForError(err)
		writeErrorJSON(w, st, code, msg, retryable)
		return
	}
	capture(summary, dash)
	writeOKJSON(w, http.StatusOK, summary)
}

func (s *Server) handleNetworkInterfaces(w http.ResponseWriter, r *http.Request) {
	ifaces, err := s.opts.Gateway.ListInterfaces(r.Context())
	if err != nil {
		st, code, msg, retryable := httpStatusForError(err)
		writeErrorJSON(w, st, code, msg, retryable)
		return
	}
	writeOKJSON(w, http.StatusOK, map[string]any{"interfaces": ifaces})
}

func (s *Server) handleKeepAliveGet(w http.ResponseWriter, _ *http.Request) {
	writeOKJSON(w, http.StatusOK, s.keepAlive.Snapshot())
}

func (s *Server) handleKeepAlivePut(w http.ResponseWriter, r *http.Request) {
	var cfg KeepAliveConfig
	if err := decodeJSONBody(r, &cfg); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "invalid keep-alive config JSON", false)
		return
	}
	snap := s.keepAlive.UpdateConfig(cfg)
	writeOKJSON(w, http.StatusOK, snap)
}

// The empty string intentionally targets all enabled rules. Require exactly
// one field, including for older clients, so invalid targets cannot widen scope.
func triggerID(r *http.Request) (string, bool) {
	if r.Body == nil {
		return "", false
	}
	d := json.NewDecoder(http.MaxBytesReader(nil, r.Body, maxJSONBodyBytes))
	open, err := d.Token()
	if err != nil || open != json.Delim('{') {
		return "", false
	}
	field, err := d.Token()
	if err != nil || field != "rule_id" {
		return "", false
	}
	value, err := d.Token()
	id, ok := value.(string)
	if err != nil || !ok || strings.TrimSpace(id) != id {
		return "", false
	}
	closeToken, err := d.Token()
	if err != nil || closeToken != json.Delim('}') {
		return "", false
	}
	_, err = d.Token()
	return id, err == io.EOF
}

func (s *Server) handleKeepAliveTrigger(w http.ResponseWriter, r *http.Request) {
	id, valid := triggerID(r)
	if !valid {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "explicit rule_id required", false)
		return
	}
	snap, ok := s.keepAlive.triggerNow(id)
	if !ok {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "unknown or disabled rule", false)
		return
	}
	writeOKJSON(w, http.StatusOK, snap)
}

func (s *Server) handleDesktopOpenDashboard(w http.ResponseWriter, _ *http.Request) {
	if s.opts.OnOpenDashboard == nil {
		writeOKJSON(w, http.StatusOK, map[string]any{"handled": false})
		return
	}
	s.opts.OnOpenDashboard()
	writeOKJSON(w, http.StatusOK, map[string]any{"handled": true})
}

func (s *Server) handleDesktopAutostartGet(w http.ResponseWriter, _ *http.Request) {
	if s.opts.Autostart == nil {
		writeOKJSON(w, http.StatusOK, map[string]any{"available": false, "enabled": false})
		return
	}
	enabled, err := s.opts.Autostart.IsEnabled()
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "internal", "failed to inspect autostart state", false)
		return
	}
	writeOKJSON(w, http.StatusOK, map[string]any{"available": true, "enabled": enabled})
}

func (s *Server) handleDesktopAutostartPut(w http.ResponseWriter, r *http.Request) {
	if s.opts.Autostart == nil {
		writeErrorJSON(w, http.StatusBadRequest, "unsupported", "autostart is only available in desktop mode", false)
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "invalid JSON request body", false)
		return
	}
	if err := s.opts.Autostart.SetEnabled(req.Enabled); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "internal", "failed to update autostart setting", false)
		return
	}
	outcome := "disabled"
	if req.Enabled {
		outcome = "enabled"
	}
	s.broker.RecordActivity("autostart", outcome, "", "desktop autostart "+outcome)
	writeOKJSON(w, http.StatusOK, map[string]any{"available": true, "enabled": req.Enabled})
}

func (s *Server) handleKeepAliveToggleAll(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if err := decodeJSONBody(r, &req); err != nil || req.Enabled == nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "enabled must be a boolean", false)
		return
	}
	writeOKJSON(w, http.StatusOK, s.keepAlive.SetAllEnabled(*req.Enabled))
}

func (s *Server) handleDesktopWindow(w http.ResponseWriter, r *http.Request) {
	if s.opts.Window == nil {
		writeErrorJSON(w, http.StatusBadRequest, "unsupported", "window controls are only available in desktop mode", false)
		return
	}
	var req struct {
		Action  string `json:"action"`
		Edge    string `json:"edge,omitempty"`
		Mode    string `json:"mode,omitempty"`
		Enabled *bool  `json:"enabled,omitempty"`
		DX      *int32 `json:"dx,omitempty"`
		DY      *int32 `json:"dy,omitempty"`
		AnchorX *int32 `json:"anchor_x,omitempty"`
		AnchorY *int32 `json:"anchor_y,omitempty"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "invalid JSON request body", false)
		return
	}
	var actionErr error
	switch strings.ToLower(strings.TrimSpace(req.Action)) {
	case "set_mode":
		if req.Mode != "mini" && req.Mode != "full" {
			writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "mode must be full or mini", false)
			return
		}
		actionErr = s.opts.Window.SetMode(req.Mode)
	case "set_always_on_top":
		if req.Enabled == nil {
			writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "enabled is required", false)
			return
		}
		actionErr = s.opts.Window.SetAlwaysOnTop(*req.Enabled)
	case "tray_drag":
		if (req.AnchorX == nil) != (req.AnchorY == nil) {
			writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "anchor_x and anchor_y must be provided together", false)
			return
		}
		s.opts.Window.TrayDrag(req.AnchorX, req.AnchorY)
	case "tray_drop":
		if req.DX == nil || req.DY == nil {
			writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "dx and dy are required", false)
			return
		}
		actionErr = s.opts.Window.TrayDrop(int(*req.DX), int(*req.DY))
	case "tray_close":
		s.opts.Window.TrayClose()
	case "tray_expand":
		actionErr = s.opts.Window.TrayExpand()
	case "minimize":
		s.opts.Window.Minimize()
	case "maximize", "toggle_maximize":
		s.opts.Window.ToggleMaximise()
	case "close", "hide":
		s.opts.Window.Close()
	case "drag":
		s.opts.Window.StartDrag()
	case "resize":
		s.opts.Window.StartResize(strings.ToLower(strings.TrimSpace(req.Edge)))
	default:
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "unsupported window action", false)
		return
	}
	if actionErr != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "state_error", "could not update desktop window", false)
		return
	}
	writeOKJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func parseAuthMethod(raw string) (ipgw.AuthMethod, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "password":
		return ipgw.AuthMethodPassword, nil
	case "qr", "terminal_qr":
		return ipgw.AuthMethodTerminalQR, nil
	case "key":
		return ipgw.AuthMethodKey, nil
	default:
		return "", fmt.Errorf("unsupported auth method %q (expected password, qr, or key)", raw)
	}
}

func parseQRProvider(raw string) (ipgw.QRProvider, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return "", nil
	case "neu":
		return ipgw.QRProviderNEU, nil
	case "wechat":
		return ipgw.QRProviderWeChat, nil
	default:
		return "", fmt.Errorf("unsupported qr_provider %q (expected neu or wechat)", raw)
	}
}
