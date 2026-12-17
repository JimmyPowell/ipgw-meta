package webui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/app"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

// --- 1.7.0 CAS SMS Login Handlers (ADR-0032) ---

func (s *Server) handleSMSStart(w http.ResponseWriter, r *http.Request) {
	if !s.isSecureTransport(r) {
		writeErrorJSON(w, http.StatusForbidden, "insecure_transport", "SMS login over plaintext non-loopback HTTP is forbidden; use loopback or HTTPS", false)
		return
	}
	var req struct {
		Profile          string `json:"profile"`
		ExpectedUsername string `json:"expected_username,omitempty"`
		BindIP           string `json:"bind_ip"`
		Switch           bool   `json:"switch"`
	}
	if err := decodeJSONBody(r, &req); err != nil && !errors.Is(err, io.EOF) {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "invalid JSON request body", false)
		return
	}
	st, err := s.sms.Start(context.Background(), app.LoginOptions{
		RequestOptions: app.RequestOptions{
			Profile: strings.TrimSpace(req.Profile),
			BindIP:  strings.TrimSpace(req.BindIP),
		},
		ExpectedUsername: strings.TrimSpace(req.ExpectedUsername),
		Switch:           req.Switch,
		Method:           ipgw.AuthMethodSMS,
	})
	if err != nil {
		stCode, code, msg, retryable := httpStatusForError(err)
		writeErrorJSON(w, stCode, code, msg, retryable)
		return
	}
	writeOKJSON(w, http.StatusAccepted, st)
}

func (s *Server) handleSMSCaptcha(w http.ResponseWriter, r *http.Request) {
	if !s.isSecureTransport(r) {
		writeErrorJSON(w, http.StatusForbidden, "insecure_transport", "submitting phone or CAPTCHA over plaintext non-loopback HTTP is forbidden", false)
		return
	}
	var req struct {
		Phone       string `json:"phone"`
		CaptchaCode string `json:"captcha_code"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "invalid JSON request body", false)
		return
	}
	phone := strings.TrimSpace(req.Phone)
	captcha := strings.TrimSpace(req.CaptchaCode)
	if phone == "" || captcha == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "phone and captcha_code are required", false)
		return
	}
	st, err := s.sms.SubmitCaptcha(phone, captcha)
	if err != nil {
		writeErrorJSON(w, http.StatusConflict, "invalid_state", err.Error(), false)
		return
	}
	writeOKJSON(w, http.StatusAccepted, st)
}

func (s *Server) handleSMSCode(w http.ResponseWriter, r *http.Request) {
	if !s.isSecureTransport(r) {
		writeErrorJSON(w, http.StatusForbidden, "insecure_transport", "submitting SMS verification code over plaintext non-loopback HTTP is forbidden", false)
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "invalid JSON request body", false)
		return
	}
	code := strings.TrimSpace(req.Code)
	if code == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "SMS verification code is required", false)
		return
	}
	st, err := s.sms.SubmitCode(code)
	if err != nil {
		writeErrorJSON(w, http.StatusConflict, "invalid_state", err.Error(), false)
		return
	}
	writeOKJSON(w, http.StatusAccepted, st)
}

func (s *Server) handleSMSStatus(w http.ResponseWriter, _ *http.Request) {
	writeOKJSON(w, http.StatusOK, s.sms.Status())
}

func (s *Server) handleSMSCancel(w http.ResponseWriter, _ *http.Request) {
	writeOKJSON(w, http.StatusOK, s.sms.Cancel())
}

// --- QR-Authenticated Self-Service Dashboard Fetch (for Gateway Key users) ---

func (s *Server) handleDashboardQRStart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Profile          string `json:"profile"`
		ExpectedUsername string `json:"expected_username,omitempty"`
		BindIP           string `json:"bind_ip"`
		QRProvider       string `json:"qr_provider,omitempty"`
	}
	if err := decodeJSONBody(r, &req); err != nil && !errors.Is(err, io.EOF) {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "invalid JSON request body", false)
		return
	}
	qrProvider, err := parseQRProvider(req.QRProvider)
	if err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", err.Error(), false)
		return
	}
	st, err := s.qr.StartDashboardFetch(context.Background(), app.DashboardOptions{
		RequestOptions: app.RequestOptions{
			Profile: strings.TrimSpace(req.Profile),
			BindIP:  strings.TrimSpace(req.BindIP),
		},
		ExpectedUsername: strings.TrimSpace(req.ExpectedUsername),
		Method:           ipgw.AuthMethodTerminalQR,
		QRProvider:       qrProvider,
	})
	if err != nil {
		stCode, code, msg, retryable := httpStatusForError(err)
		writeErrorJSON(w, stCode, code, msg, retryable)
		return
	}
	writeOKJSON(w, http.StatusAccepted, st)
}

// --- Paginated Account History (Usage / Bills / Recharges) ---

func parsePageQuery(r *http.Request) (int, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("page"))
	if raw == "" {
		return 1, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("page must be a positive integer")
	}
	return n, nil
}

func (s *Server) handleAccountUsage(w http.ResponseWriter, r *http.Request) {
	page, err := parsePageQuery(r)
	if err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", err.Error(), false)
		return
	}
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

	records, err := dash.ListUsageHistory(r.Context(), ipgw.PageRequest{Page: page})
	if err != nil {
		st, code, msg, retryable := httpStatusForError(err)
		writeErrorJSON(w, st, code, msg, retryable)
		return
	}
	capture(records, dash)
	writeOKJSON(w, http.StatusOK, map[string]any{"page": page, "records": records})
}

func (s *Server) handleAccountBills(w http.ResponseWriter, r *http.Request) {
	page, err := parsePageQuery(r)
	if err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", err.Error(), false)
		return
	}
	opts, errStatus, errCode, errMsg := s.dashboardOptionsFromRequest(r)
	if errStatus != 0 {
		writeErrorJSON(w, errStatus, errCode, errMsg, false)
		return
	}
	requested := opts.Profile
	scope, err := s.billScope(requested)
	if err != nil {
		writeErrorJSON(w, 400, "config", "账号配置不可用", false)
		return
	}
	opts.Profile = scope.profile
	opts.ExpectedUsername = scope.user
	if opts.Credentials != nil && opts.BindIP == "" {
		opts.BindIP = scope.bind
	}
	before, loadErr := s.updateHistory(scope, nil)
	capture := s.prepareCapture(r, opts.Profile)
	dash, err := s.openUIDashboard(r.Context(), opts)
	if err != nil {
		st, code, msg, retryable := httpStatusForError(err)
		writeErrorJSON(w, st, code, msg, retryable)
		return
	}
	defer dash.Close()

	records, err := dash.ListBills(r.Context(), ipgw.PageRequest{Page: page})
	if err != nil {
		st, code, msg, retryable := httpStatusForError(err)
		writeErrorJSON(w, st, code, msg, retryable)
		return
	}
	after, err := s.billScope(requested)
	if err != nil || after.key != scope.key {
		writeErrorJSON(w, 409, "config", "账号已变化，请重新查询", false)
		return
	}
	now := time.Now()
	points := s.observedBills(scope, before.Revision, records, now)
	if loadErr == nil && before.Enabled && len(points) > 0 {
		_, loadErr = s.updateHistory(scope, func(h *billHistory) error {
			if h.Revision != before.Revision || !h.Enabled {
				return errHistoryChanged
			}
			h.merge(points, now)
			return nil
		})
	}
	data := map[string]any{"page": page, "records": records, "points": points, "queried_at": now.UTC(), "revision": before.Revision}
	if loadErr != nil {
		data["history_warning"] = "本地趋势未更新，请重新检查保存设置或存储权限。"
	}
	capture(records, dash)
	writeOKJSON(w, http.StatusOK, data)
}

func (s *Server) handleAccountRecharges(w http.ResponseWriter, r *http.Request) {
	page, err := parsePageQuery(r)
	if err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", err.Error(), false)
		return
	}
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

	records, err := dash.ListRecharges(r.Context(), ipgw.PageRequest{Page: page})
	if err != nil {
		st, code, msg, retryable := httpStatusForError(err)
		writeErrorJSON(w, st, code, msg, retryable)
		return
	}
	capture(records, dash)
	writeOKJSON(w, http.StatusOK, map[string]any{"page": page, "records": records})
}

// --- Multi-NIC Network Scan ---

type networkScanItem struct {
	Interface ipgw.Interface `json:"interface"`
	Status    *ipgw.Status   `json:"status,omitempty"`
	Error     *apiErrorBody  `json:"error,omitempty"`
}

func (s *Server) handleNetworkScan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Scope  string `json:"scope"`
		BindIP string `json:"bind_ip"`
	}
	if err := decodeJSONBody(r, &req); err != nil && !errors.Is(err, io.EOF) {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "invalid JSON request body", false)
		return
	}
	scope := strings.ToLower(strings.TrimSpace(req.Scope))
	if scope == "" {
		scope = "all"
	}
	if scope != "all" && scope != "bound" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "scope must be all or bound", false)
		return
	}
	bindIP := strings.TrimSpace(req.BindIP)
	if scope == "bound" && bindIP == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "bind_ip is required when scope=bound", false)
		return
	}

	ifaces, err := s.opts.Gateway.ListInterfaces(r.Context())
	if err != nil {
		st, code, msg, retryable := httpStatusForError(err)
		writeErrorJSON(w, st, code, msg, retryable)
		return
	}

	selected := ifaces
	if scope == "bound" {
		selected = nil
		for _, iface := range ifaces {
			if iface.IP.String() == bindIP {
				selected = append(selected, iface)
			}
		}
		if len(selected) == 0 {
			writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "no local interface matches bind_ip", false)
			return
		}
	}

	results := make([]networkScanItem, 0, len(selected))
	for _, iface := range selected {
		probeCtx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		st, probeErr := s.opts.Gateway.Status(probeCtx, app.RequestOptions{BindIP: iface.IP.String()})
		cancel()

		item := networkScanItem{Interface: iface}
		if probeErr != nil {
			_, code, msg, retryable := httpStatusForError(probeErr)
			item.Error = &apiErrorBody{Code: code, Message: msg, Retryable: retryable}
		} else {
			stCopy := st
			item.Status = &stCopy
		}
		results = append(results, item)
	}
	writeOKJSON(w, http.StatusOK, map[string]any{"results": results})
}

// --- Preferences & Multi-NIC Keep-Alive Rules ---

func (s *Server) handlePreferencesGet(w http.ResponseWriter, _ *http.Request) {
	writeOKJSON(w, http.StatusOK, s.stateStore.Preferences())
}

func (s *Server) handlePreferencesPut(w http.ResponseWriter, r *http.Request) {
	var req Preferences
	if err := decodeJSONBody(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "invalid preferences JSON", false)
		return
	}
	saved, err := s.stateStore.SetPreferences(req)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "internal", "failed to save preferences", false)
		return
	}
	s.syncWindowPreferences()
	writeOKJSON(w, http.StatusOK, saved)
}

func (s *Server) syncWindowPreferences() {
	if window, ok := s.opts.Window.(interface{ ApplyWindowPreferences() }); ok {
		window.ApplyWindowPreferences()
	}
}

func (s *Server) handleKeepAliveRuleUpsert(w http.ResponseWriter, r *http.Request) {
	var req struct {
		KeepAliveRule
		Authorize bool   `json:"authorize,omitempty"`
		Binding   string `json:"binding,omitempty"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "invalid keep-alive rule JSON", false)
		return
	}
	intent := saveRule
	if req.Authorize {
		intent = authorizeRule
	}
	snap, err := s.keepAlive.saveRule(req.KeepAliveRule, intent, req.Binding)
	if errors.Is(err, errKeepAlivePersistence) {
		writeErrorJSON(w, http.StatusInternalServerError, "internal", errKeepAlivePersistence.Error(), false)
		return
	}
	if err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", err.Error(), false)
		return
	}
	writeOKJSON(w, http.StatusOK, snap)
}

func (s *Server) handleKeepAliveRuleDelete(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "rule id is required", false)
		return
	}
	snap, err := s.keepAlive.DeleteRule(id)
	if errors.Is(err, errKeepAlivePersistence) {
		writeErrorJSON(w, http.StatusInternalServerError, "internal", errKeepAlivePersistence.Error(), false)
		return
	}
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", err.Error(), false)
		return
	}
	writeOKJSON(w, http.StatusOK, snap)
}

// --- Read-Only UI Update Check ---

const defaultUIReleasesURL = "https://api.github.com/repos/UnbalancedCat/ipgw-meta/releases?per_page=20"

type UpdateChannelResult struct {
	CurrentVersion  string `json:"current_version"`
	LatestVersion   string `json:"latest_version,omitempty"`
	UpdateAvailable bool   `json:"update_available"`
	Platform        string `json:"platform"`
	ReleaseURL      string `json:"release_url,omitempty"`
	Error           string `json:"error,omitempty"`
}

type DualUpdateCheckResult struct {
	UI UpdateChannelResult `json:"ui"`
	// Core reports the bundled version for clients using the existing API shape.
	Core UpdateChannelResult `json:"core"`
}

func (s *Server) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	checkCtx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	platform := runtime.GOOS + "-" + runtime.GOARCH
	result := DualUpdateCheckResult{
		UI: UpdateChannelResult{
			CurrentVersion: s.opts.Version,
			Platform:       platform,
		},
		Core: UpdateChannelResult{
			CurrentVersion: s.opts.CoreVersion,
			Platform:       platform,
		},
	}

	if !isTrackableReleaseVersion(s.opts.Version) {
		writeOKJSON(w, http.StatusOK, result)
		return
	}
	uiURL := s.opts.UIReleasesURL
	if uiURL == "" {
		uiURL = defaultUIReleasesURL
	}
	if uiRes, err := checkUIRelease(checkCtx, uiURL, s.opts.Version, platform); err != nil {
		result.UI.Error = err.Error()
	} else {
		result.UI = uiRes
	}

	writeOKJSON(w, http.StatusOK, result)
}

type ReleaseNoteItem struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name,omitempty"`
	PublishedAt string `json:"published_at,omitempty"`
	Body        string `json:"body,omitempty"`
	HTMLURL     string `json:"html_url,omitempty"`
	Prerelease  bool   `json:"prerelease,omitempty"`
}

type ChangelogResponse struct {
	Deferred           bool              `json:"deferred,omitempty"`
	Mode               string            `json:"mode,omitempty"`
	Claim              string            `json:"claim,omitempty"`
	Claimed            bool              `json:"claimed_elsewhere,omitempty"`
	BillingIntro       bool              `json:"billing_intro,omitempty"`
	CurrentVersion     string            `json:"current_version"`
	LastSeenVersion    string            `json:"last_seen_version,omitempty"`
	ShouldShowWhatsNew bool              `json:"should_show_whats_new"`
	Releases           []ReleaseNoteItem `json:"releases"`
	Error              string            `json:"error,omitempty"`
}

// Desktop has a new server per process. A WebUI document claims its own preview.
func (s *Server) handleDevPreview(w http.ResponseWriter, _ *http.Request) {
	if s.stateStore.loadErr != nil {
		writeErrorJSON(w, 500, "intro_unavailable", "请检查本机界面状态文件", false)
		return
	}
	pref := s.stateStore.Preferences()
	show := !isTrackableReleaseVersion(s.opts.Version) && (pref.DevHistoryPreview == nil || *pref.DevHistoryPreview)
	if show && !s.introVisible() {
		writeOKJSON(w, http.StatusOK, map[string]bool{"show": false, "deferred": true})
		return
	}
	if s.opts.Window != nil {
		show = show && s.previewClaimed.CompareAndSwap(false, true)
	}
	writeOKJSON(w, http.StatusOK, map[string]bool{"show": show})
}

func isTrackableReleaseVersion(ver string) bool {
	v := strings.TrimSpace(ver)
	if v == "" || v == "dev" || strings.HasPrefix(v, "dev-") {
		return false
	}
	return true
}

// fetchUIChangelogFn can be overridden in unit tests to avoid live network calls.
var fetchUIChangelogFn = fetchUIChangelog

func (s *Server) handleUpdateChangelog(w http.ResponseWriter, r *http.Request) {
	currentVersion := strings.TrimSpace(s.opts.Version)
	lastSeen := strings.TrimSpace(s.stateStore.LastSeenVersion())
	onlyCheck := strings.TrimSpace(r.URL.Query().Get("only_check")) == "1"

	historyIntro := isHistoryIntro(currentVersion)
	if onlyCheck && (r.URL.Query().Get("local") == "1" || historyIntro) {
		s.checkIntroduction(w, r, currentVersion)
		return
	}
	shouldShow := false
	if isTrackableReleaseVersion(currentVersion) {
		if lastSeen == "" && onlyCheck {
			// Fresh install: silently record current version without interrupting the user.
			_ = s.stateStore.SetLastSeenVersion(currentVersion)
			lastSeen = currentVersion
		} else if newerUI(currentVersion, lastSeen) {
			shouldShow = true
		}
	}

	resp := ChangelogResponse{
		CurrentVersion:     currentVersion,
		LastSeenVersion:    lastSeen,
		ShouldShowWhatsNew: shouldShow,
		Releases:           []ReleaseNoteItem{},
	}

	if onlyCheck && (!shouldShow || historyIntro) {
		writeOKJSON(w, http.StatusOK, resp)
		return
	}

	uiURL := s.opts.UIReleasesURL
	if uiURL == "" {
		uiURL = defaultUIReleasesURL
	}
	fetchCtx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()

	items, err := fetchUIChangelogFn(fetchCtx, uiURL, 5)
	if err != nil {
		resp.Error = err.Error()
	} else {
		if onlyCheck && shouldShow {
			items = filterIncrementalReleases(items, lastSeen)
		}
		resp.Releases = items
	}
	writeOKJSON(w, http.StatusOK, resp)
}

func filterIncrementalReleases(items []ReleaseNoteItem, lastSeen string) []ReleaseNoteItem {
	if len(items) == 0 {
		return items
	}
	seen := strings.TrimSpace(lastSeen)
	if seen == "" {
		return items[:1]
	}
	filtered := make([]ReleaseNoteItem, 0, len(items))
	for _, item := range items {
		if strings.EqualFold(strings.TrimSpace(item.TagName), seen) {
			break
		}
		filtered = append(filtered, item)
	}
	if len(filtered) == 0 {
		return items[:1]
	}
	return filtered
}

const (
	changelogStartMarker    = "<!-- changelog-start -->"
	changelogEndMarker      = "<!-- changelog-end -->"
	maxChangelogSummaryRune = 2000
)

func extractChangelogSummary(raw string) string {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	normalized = strings.TrimSpace(normalized)
	if normalized == "" {
		return ""
	}

	lower := strings.ToLower(normalized)
	if sIdx := strings.Index(lower, changelogStartMarker); sIdx >= 0 {
		contentStart := sIdx + len(changelogStartMarker)
		if eIdx := strings.Index(lower[contentStart:], changelogEndMarker); eIdx >= 0 {
			inner := cleanMarkdownEdges(normalized[contentStart : contentStart+eIdx])
			if inner != "" {
				return truncateRunes(inner, maxChangelogSummaryRune)
			}
		}
	}

	lines := strings.Split(normalized, "\n")
	type mdSection struct {
		heading string
		level   int
		lines   []string
	}
	var sections []mdSection
	cur := mdSection{}
	inFence := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			cur.lines = append(cur.lines, line)
			continue
		}
		if !inFence {
			if lvl, title, ok := parseMarkdownHeading(trimmed); ok {
				if isBoilerplateTailHeading(title) {
					break
				}
				sections = append(sections, cur)
				cur = mdSection{
					heading: title,
					level:   lvl,
					lines:   []string{line},
				}
				continue
			}
		}
		cur.lines = append(cur.lines, line)
	}
	sections = append(sections, cur)

	hasChangeSection := false
	for _, sec := range sections {
		if isChangelogHeading(sec.heading) {
			hasChangeSection = true
			break
		}
	}

	var kept []string
	for _, sec := range sections {
		if sec.level == 0 {
			// Preamble before the first heading.
			if !hasChangeSection {
				cleaned := stripBoilerplatePreamble(sec.lines)
				if cleaned != "" {
					kept = append(kept, cleaned)
				}
			}
			continue
		}
		// Drop redundant top-level release title (e.g. "## IPGW-Meta 桌面客户端（GUI）与 WebUI ui-v...").
		if isReleaseTitleHeading(sec.heading) {
			if !hasChangeSection {
				cleaned := stripBoilerplatePreamble(sec.lines[1:])
				if cleaned != "" {
					kept = append(kept, cleaned)
				}
			}
			continue
		}
		if hasChangeSection && isGenericFeatureHeading(sec.heading) {
			continue
		}
		block := cleanMarkdownEdges(strings.Join(sec.lines, "\n"))
		if block != "" {
			kept = append(kept, block)
		}
	}

	result := cleanMarkdownEdges(strings.Join(kept, "\n\n"))
	if result == "" {
		result = cleanMarkdownEdges(normalized)
	}
	return truncateRunes(result, maxChangelogSummaryRune)
}

func parseMarkdownHeading(trimmed string) (int, string, bool) {
	lvl := 0
	for lvl < len(trimmed) && lvl < 6 && trimmed[lvl] == '#' {
		lvl++
	}
	if lvl == 0 || lvl >= len(trimmed) || trimmed[lvl] != ' ' {
		return 0, "", false
	}
	return lvl, strings.TrimSpace(trimmed[lvl+1:]), true
}

func isBoilerplateTailHeading(title string) bool {
	t := strings.ToLower(strings.TrimSpace(title))
	for _, kw := range []string{
		"快速安装", "手动下载", "首次运行提示", "一键安装", "docker 部署",
		"installation", "quick start", "quick install", "downloads",
	} {
		if strings.Contains(t, kw) {
			return true
		}
	}
	return false
}

func isChangelogHeading(title string) bool {
	t := strings.ToLower(strings.TrimSpace(title))
	for _, kw := range []string{
		"本次更新", "更新内容", "更新日志", "主要变更", "变更说明", "变更记录", "新增与修复",
		"what's changed", "changelog", "release notes", "changes",
	} {
		if strings.Contains(t, kw) {
			return true
		}
	}
	return false
}

func isGenericFeatureHeading(title string) bool {
	t := strings.ToLower(strings.TrimSpace(title))
	return strings.Contains(t, "核心功能") || strings.Contains(t, "core features")
}

func isReleaseTitleHeading(title string) bool {
	t := strings.ToLower(strings.TrimSpace(title))
	return strings.HasPrefix(t, "ipgw-meta")
}

func stripBoilerplatePreamble(lines []string) string {
	var out []string
	skippingNote := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if skippingNote {
			if strings.HasPrefix(trimmed, ">") {
				continue
			}
			skippingNote = false
		}
		if strings.HasPrefix(trimmed, ">") && strings.Contains(trimmed, "[!NOTE]") {
			skippingNote = true
			continue
		}
		out = append(out, line)
	}
	return cleanMarkdownEdges(strings.Join(out, "\n"))
}

func cleanMarkdownEdges(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	for len(lines) > 0 {
		t := strings.TrimSpace(lines[0])
		if t == "" || t == "---" || t == "***" || t == "___" {
			lines = lines[1:]
			continue
		}
		break
	}
	for len(lines) > 0 {
		t := strings.TrimSpace(lines[len(lines)-1])
		if t == "" || t == "---" || t == "***" || t == "___" {
			lines = lines[:len(lines)-1]
			continue
		}
		break
	}
	var compact []string
	blankRun := 0
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			blankRun++
			if blankRun <= 1 {
				compact = append(compact, "")
			}
			continue
		}
		blankRun = 0
		compact = append(compact, line)
	}
	return strings.TrimSpace(strings.Join(compact, "\n"))
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return s
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return strings.TrimSpace(string(runes[:maxRunes])) + "\n…"
}

func fetchUIChangelog(ctx context.Context, rawURL string, limit int) ([]ReleaseNoteItem, error) {
	if limit <= 0 {
		limit = 5
	}
	u, err := url.Parse(rawURL)
	if err != nil || !strings.EqualFold(u.Scheme, "https") {
		return nil, errors.New("UI changelog URL must use HTTPS")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), http.NoBody)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "IPGW-Meta-WebUI/1 (+https://github.com/UnbalancedCat/ipgw-meta)")
	req.Header.Set("Accept", "application/vnd.github+json")

	httpClient := &http.Client{Timeout: 12 * time.Second}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("release list request failed with status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}

	var releases []struct {
		TagName     string `json:"tag_name"`
		Name        string `json:"name"`
		PublishedAt string `json:"published_at"`
		Body        string `json:"body"`
		HTMLURL     string `json:"html_url"`
		Draft       bool   `json:"draft"`
		Prerelease  bool   `json:"prerelease"`
	}
	if err := json.Unmarshal(body, &releases); err != nil {
		return nil, errors.New("invalid release list JSON")
	}

	out := make([]ReleaseNoteItem, 0, limit)
	for _, rel := range releases {
		if rel.Draft || !strings.HasPrefix(rel.TagName, "ui-v") {
			continue
		}
		notes := extractChangelogSummary(rel.Body)
		out = append(out, ReleaseNoteItem{
			TagName:     rel.TagName,
			Name:        strings.TrimSpace(rel.Name),
			PublishedAt: rel.PublishedAt,
			Body:        notes,
			HTMLURL:     rel.HTMLURL,
			Prerelease:  rel.Prerelease,
		})
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func checkUIRelease(ctx context.Context, rawURL, currentVersion, platform string) (UpdateChannelResult, error) {
	res := UpdateChannelResult{
		CurrentVersion: currentVersion,
		Platform:       platform,
	}
	u, err := url.Parse(rawURL)
	if err != nil || !strings.EqualFold(u.Scheme, "https") {
		return res, errors.New("UI release check URL must use HTTPS")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), http.NoBody)
	if err != nil {
		return res, err
	}
	req.Header.Set("User-Agent", "IPGW-Meta-WebUI/1 (+https://github.com/UnbalancedCat/ipgw-meta)")
	req.Header.Set("Accept", "application/vnd.github+json")

	httpClient := &http.Client{Timeout: 12 * time.Second}
	resp, err := httpClient.Do(req)
	if err != nil {
		return res, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return res, fmt.Errorf("release list request failed with status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return res, err
	}

	var releases []struct {
		TagName    string `json:"tag_name"`
		HTMLURL    string `json:"html_url"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	if err := json.Unmarshal(body, &releases); err != nil {
		return res, errors.New("invalid release list JSON")
	}

	curVer, hasCurVer := parseSimpleSemVer(strings.TrimPrefix(strings.TrimPrefix(currentVersion, "ui-v"), "v"))
	allowPrerelease := !hasCurVer || curVer.prerelease != ""

	var bestTag, bestURL string
	var bestVer simpleSemVer
	hasBest := false

	for _, rel := range releases {
		if rel.Draft {
			continue
		}
		if rel.Prerelease && !allowPrerelease {
			continue
		}
		if !strings.HasPrefix(rel.TagName, "ui-v") {
			continue
		}
		v, ok := parseSimpleSemVer(strings.TrimPrefix(rel.TagName, "ui-v"))
		if !ok {
			continue
		}
		if v.prerelease != "" && !allowPrerelease {
			continue
		}
		if !hasBest || compareSimpleSemVer(v, bestVer) > 0 {
			bestVer = v
			bestTag = rel.TagName
			bestURL = rel.HTMLURL
			hasBest = true
		}
	}

	if !hasBest {
		res.LatestVersion = ""
		res.UpdateAvailable = false
		return res, nil
	}
	res.LatestVersion = bestTag
	res.ReleaseURL = bestURL
	if !hasCurVer {
		res.UpdateAvailable = true
	} else {
		res.UpdateAvailable = compareSimpleSemVer(bestVer, curVer) > 0
	}
	return res, nil
}

type simpleSemVer struct {
	core       [3]int
	prerelease string
}

func parseSimpleSemVer(raw string) (simpleSemVer, bool) {
	s := strings.TrimSpace(raw)
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	pre := ""
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		pre = s[idx+1:]
		s = s[:idx]
		if pre == "" {
			return simpleSemVer{}, false
		}
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return simpleSemVer{}, false
	}
	var out simpleSemVer
	for i := 0; i < 3; i++ {
		n, err := strconv.Atoi(parts[i])
		if err != nil || n < 0 {
			return simpleSemVer{}, false
		}
		out.core[i] = n
	}
	out.prerelease = pre
	return out, true
}

func compareSimpleSemVer(a, b simpleSemVer) int {
	for i := 0; i < 3; i++ {
		if a.core[i] != b.core[i] {
			if a.core[i] > b.core[i] {
				return 1
			}
			return -1
		}
	}
	// Release > prerelease
	if a.prerelease == "" && b.prerelease == "" {
		return 0
	}
	if a.prerelease == "" {
		return 1
	}
	if b.prerelease == "" {
		return -1
	}
	ap := strings.Split(a.prerelease, ".")
	bp := strings.Split(b.prerelease, ".")
	limit := len(ap)
	if len(bp) < limit {
		limit = len(bp)
	}
	for i := 0; i < limit; i++ {
		if ap[i] == bp[i] {
			continue
		}
		an, aErr := strconv.Atoi(ap[i])
		bn, bErr := strconv.Atoi(bp[i])
		switch {
		case aErr == nil && bErr == nil:
			if an > bn {
				return 1
			}
			return -1
		case aErr == nil:
			return -1
		case bErr == nil:
			return 1
		default:
			if ap[i] > bp[i] {
				return 1
			}
			return -1
		}
	}
	if len(ap) > len(bp) {
		return 1
	}
	if len(ap) < len(bp) {
		return -1
	}
	return 0
}

// provisionProfileSecret writes a validated file credential.
func (s *Server) provisionProfileSecret(reference, secret string) (string, error) {
	if strings.TrimSpace(s.opts.ConfigBaseDir) == "" {
		return "", errors.New("config base directory is unavailable for file credential storage")
	}
	if filepath.IsAbs(reference) {
		return "", errors.New("file credential reference must be a relative path inside the config directory when writing from WebUI")
	}
	clean := filepath.Clean(reference)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", errors.New("file credential reference must not escape the config directory")
	}
	target := filepath.Join(s.opts.ConfigBaseDir, clean)
	if store, ok := s.opts.Store.(*config.Store); ok {
		configPath, err := filepath.Abs(store.Path)
		if err != nil {
			return "", err
		}
		targetPath, err := filepath.Abs(target)
		if err != nil {
			return "", err
		}
		if relative, err := filepath.Rel(configPath, targetPath); err == nil && relative == "." {
			return "", errors.New("file credential reference must not target the profile configuration")
		}
	}
	if err := config.EnsurePrivateDirectory(s.opts.ConfigBaseDir); err != nil {
		return "", err
	}
	if err := config.EnsurePrivateDirectory(filepath.Dir(target)); err != nil {
		return "", err
	}
	if _, err := os.Lstat(target); !errors.Is(err, os.ErrNotExist) {
		return "", errors.New("无法创建独立凭据文件")
	}
	if err := config.WritePrivateFile(target, []byte(secret)); err != nil {
		return "", fmt.Errorf("write restricted credential file: %w", err)
	}
	return filepath.ToSlash(clean), nil
}
