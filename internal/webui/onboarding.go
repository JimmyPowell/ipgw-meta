package webui

import (
	"crypto/rand"
	"net/http"
	"strings"
	"sync"
	"time"
)

// The lease only coordinates visible windows served by this process. No
// tab identity or provisional read acknowledgement is written to disk.
type introLease struct {
	sync.Mutex
	id    string
	until time.Time
}

const introTTL = 45 * time.Second

func normalizeUI(v string) string {
	return strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(v), "ui-v"), "v")
}

func newerUI(current, seen string) bool {
	a, ok := parseSimpleSemVer(normalizeUI(current))
	b, valid := parseSimpleSemVer(normalizeUI(seen))
	return ok && valid && compareSimpleSemVer(a, b) > 0
}

func (s *Server) introVisible() bool {
	if s.opts.Window == nil {
		return true
	}
	if s.stateStore.Preferences().WindowMode == "mini" {
		return false
	}
	if shell, ok := s.opts.Window.(interface{ MainWindowVisible() bool }); ok {
		return shell.MainWindowVisible()
	}
	return true
}

func (s *Server) checkIntroduction(w http.ResponseWriter, r *http.Request, version string) {
	l := &s.introduction
	l.Lock()
	defer l.Unlock()
	state := s.stateStore
	seen := state.LastSeenVersion()
	response := ChangelogResponse{CurrentVersion: version, LastSeenVersion: seen, Releases: []ReleaseNoteItem{}}
	fail := func() {
		writeErrorJSON(w, 500, "intro_unavailable", "无法核对本机版本记录，请检查配置目录和历史存储后重试", true)
	}
	response.Deferred = !s.introVisible()
	if !isTrackableReleaseVersion(version) || response.Deferred {
		writeOKJSON(w, 200, response)
		return
	}
	if state.loadErr != nil {
		fail()
		return
	}
	if _, ok := parseSimpleSemVer(normalizeUI(version)); !ok {
		fail()
		return
	}
	switch {
	case seen == "":
		accounts, err := s.historyAccountsContext(r.Context(), "")
		if err != nil || s.archive.temporary.Load() {
			fail()
			return
		}
		if len(accounts) == 0 {
			if state.setIntroduction(version, true) != nil {
				fail()
				return
			}
			response.Mode = "fresh"
			response.LastSeenVersion = version
			response.BillingIntro = true
		} else {
			response.Mode = "existing"
		}
	case newerUI(version, seen):
		response.Mode = "upgrade"
	case normalizeUI(version) == normalizeUI(seen):
		response.BillingIntro = state.billingPending()
	}
	if response.Mode == "existing" || response.Mode == "upgrade" {
		now := time.Now()
		if l.id != "" && now.Before(l.until) {
			response.Claimed = true
		} else {
			response.ShouldShowWhatsNew = true
			// Legacy checks report eligibility without claiming a window.
			if r.URL.Query().Get("local") == "1" {
				l.id = rand.Text()
				l.until = now.Add(introTTL)
				response.Claim = l.id
			}
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeOKJSON(w, 200, response)
}

func (s *Server) handleUpdateChangelogSeen(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Claim  string `json:"claim"`
		Action string `json:"action"`
	}
	if r.Body != nil && r.ContentLength != 0 && decodeJSONBody(r, &req) != nil {
		writeErrorJSON(w, 400, "invalid_request", "更新说明操作无效", false)
		return
	}
	l := &s.introduction
	l.Lock()
	defer l.Unlock()
	state := s.stateStore
	version := strings.TrimSpace(s.opts.Version)
	seen := state.LastSeenVersion()
	active := l.id != "" && time.Now().Before(l.until)
	if req.Action != "dismiss_billing" && (req.Claim != "" || active || req.Action != "") && (!active || req.Claim != l.id) {
		writeErrorJSON(w, 409, "claim_lost", "当前窗口的更新说明展示已结束", false)
		return
	}
	var err error
	switch req.Action {
	case "renew":
		l.until = time.Now().Add(introTTL)
	case "release":
		l.id = ""
	case "dismiss_billing":
		if isTrackableReleaseVersion(version) && normalizeUI(version) == normalizeUI(seen) && state.billingPending() {
			err = state.setIntroduction(seen, false)
		}
	case "", "seen":
		if isTrackableReleaseVersion(version) && (seen == "" || newerUI(version, seen)) {
			err = state.SetLastSeenVersion(version)
		}
		l.id = ""
	default:
		writeErrorJSON(w, 400, "invalid_request", "更新说明操作无效", false)
		return
	}
	if err != nil {
		writeErrorJSON(w, 500, "internal", "无法保存更新说明已读状态", true)
		return
	}
	writeOKJSON(w, 200, map[string]string{"last_seen_version": state.LastSeenVersion()})
}
