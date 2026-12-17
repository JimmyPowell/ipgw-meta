package ipgw

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/UnbalancedCat/ipgw-meta/internal/cas"
	"github.com/UnbalancedCat/ipgw-meta/internal/dashboard"
	securetransport "github.com/UnbalancedCat/ipgw-meta/internal/transport"
)

const (
	dashboardSSOPath      = "/sso/neusoft/index"
	dashboardHomePath     = "/home"
	dashboardKickPath     = "/home/delete"
	dashboardRefererDir   = "/home/index"
	dashboardUsageLogPath = "/log/detail"
	dashboardBillLogPath  = "/log/check-out"
	dashboardPayLogPath   = "/log/pay"
	dashboardLogPerPage   = "10"
)

// DashboardSession holds an in-memory authenticated session with the NEU
// self-service dashboard. Cookies and CSRF tokens are never persisted to disk
// and are discarded when Close is called.
type DashboardSession struct {
	client           *Client
	jar              http.CookieJar
	expectedUsername string
	mu               contextMutex
	closed           bool
	cached           *dashboard.HomeSnapshot
	cachedAt         time.Time
}

// OpenDashboard authenticates to the campus self-service dashboard using CAS
// (password or terminal QR), verifies that the authenticated account matches
// request.ExpectedUsername, and returns an in-memory DashboardSession.
func (c *Client) OpenDashboard(ctx context.Context, request DashboardAuthRequest) (session *DashboardSession, resultErr error) {
	if err := validatePublicCall(c, ctx); err != nil {
		return nil, err
	}
	c.emit(ctx, EventOperationStarted, "dashboard", "open", "")
	defer func() {
		c.emit(ctx, EventOperationFinished, "dashboard", "complete", observerOutcome(resultErr))
	}()

	request, err := normalizeDashboardAuthRequest(request)
	if err != nil {
		return nil, err
	}
	if err := requireHTTPS(c.endpoints.dashboard); err != nil {
		return nil, err
	}
	if err := requireHTTPS(c.endpoints.casLogin); err != nil {
		return nil, err
	}

	jar, _ := cookiejar.New(nil)
	ssoClient := c.newHTTPClient(c.dashboardSSORedirectPolicy())
	ssoClient.Jar = jar

	ssoURL := c.dashboardURL(dashboardSSOPath)
	data, response, err := c.doDashboardRequest(ctx, ssoClient, http.MethodGet, ssoURL, nil, "", htmlResponseLimit, "dashboard_sso")
	if err != nil {
		return nil, err
	}

	finalURL := ssoURL
	if response != nil && response.Request != nil && response.Request.URL != nil {
		finalURL = response.Request.URL
	}

	switch {
	case sameHTTPSOrigin(finalURL, c.endpoints.casLogin):
		if err := c.authenticateDashboardCAS(ctx, jar, request, finalURL, data, ssoURL); err != nil {
			return nil, err
		}
	case sameHTTPSOrigin(finalURL, c.endpoints.dashboard):
		// Already authenticated onto the dashboard origin.
	default:
		return nil, protocolError("dashboard_sso", "dashboard SSO redirected to an unexpected destination")
	}

	created := &DashboardSession{
		client:           c,
		jar:              jar,
		expectedUsername: request.ExpectedUsername,
		mu:               newContextMutex(),
	}
	if _, err := created.fetchHomeLocked(ctx); err != nil {
		return nil, err
	}
	return created, nil
}

// ListSessions is a one-shot convenience wrapper around OpenDashboard and
// DashboardSession.ListSessions.
func (c *Client) ListSessions(ctx context.Context, request DashboardAuthRequest) ([]OnlineSession, error) {
	session, err := c.OpenDashboard(ctx, request)
	if err != nil {
		return nil, err
	}
	defer func() { _ = session.Close() }()
	return session.ListSessions(ctx)
}

// AccountSummary is a one-shot convenience wrapper around OpenDashboard and
// DashboardSession.AccountSummary.
func (c *Client) AccountSummary(ctx context.Context, request DashboardAuthRequest) (AccountSummary, error) {
	session, err := c.OpenDashboard(ctx, request)
	if err != nil {
		return AccountSummary{}, err
	}
	defer func() { _ = session.Close() }()
	return session.AccountSummary(ctx)
}

// KickSessions is a one-shot convenience wrapper around OpenDashboard and
// DashboardSession.KickSessions / KickAllSessions.
func (c *Client) KickSessions(ctx context.Context, request KickSessionsRequest) (SessionKickResult, error) {
	if err := validatePublicCall(c, ctx); err != nil {
		return SessionKickResult{}, err
	}
	var ids []string
	if request.All {
		if len(request.SessionIDs) != 0 {
			return SessionKickResult{}, newError(CodeInvalidArgument, "cannot combine all-session kick with explicit session IDs", false, nil)
		}
	} else {
		var err error
		ids, err = validateSessionIDs(request.SessionIDs)
		if err != nil {
			return SessionKickResult{}, err
		}
	}
	session, err := c.OpenDashboard(ctx, request.Auth)
	if err != nil {
		return SessionKickResult{}, err
	}
	defer func() { _ = session.Close() }()
	if request.All {
		return session.KickAllSessions(ctx)
	}
	return session.KickSessions(ctx, ids)
}

// ListUsageHistory is a one-shot convenience wrapper around OpenDashboard and
// DashboardSession.ListUsageHistory.
func (c *Client) ListUsageHistory(ctx context.Context, auth DashboardAuthRequest, page PageRequest) ([]UsageRecord, error) {
	if _, err := normalizePage(page); err != nil {
		return nil, err
	}
	session, err := c.OpenDashboard(ctx, auth)
	if err != nil {
		return nil, err
	}
	defer func() { _ = session.Close() }()
	return session.ListUsageHistory(ctx, page)
}

// ListBills is a one-shot convenience wrapper around OpenDashboard and
// DashboardSession.ListBills.
func (c *Client) ListBills(ctx context.Context, auth DashboardAuthRequest, page PageRequest) ([]BillRecord, error) {
	if _, err := normalizePage(page); err != nil {
		return nil, err
	}
	session, err := c.OpenDashboard(ctx, auth)
	if err != nil {
		return nil, err
	}
	defer func() { _ = session.Close() }()
	return session.ListBills(ctx, page)
}

// ListRecharges is a one-shot convenience wrapper around OpenDashboard and
// DashboardSession.ListRecharges.
func (c *Client) ListRecharges(ctx context.Context, auth DashboardAuthRequest, page PageRequest) ([]RechargeRecord, error) {
	if _, err := normalizePage(page); err != nil {
		return nil, err
	}
	session, err := c.OpenDashboard(ctx, auth)
	if err != nil {
		return nil, err
	}
	defer func() { _ = session.Close() }()
	return session.ListRecharges(ctx, page)
}

// Close releases in-memory session state and marks the session unusable.
func (s *DashboardSession) Close() error {
	if s == nil || s.mu.token == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.jar = nil
	s.cached = nil
	return nil
}

// Refresh forces a fresh fetch and verification of the dashboard home snapshot.
func (s *DashboardSession) Refresh(ctx context.Context) (resultErr error) {
	if err := validateDashboardSession(s, ctx); err != nil {
		return err
	}
	s.client.emit(ctx, EventOperationStarted, "dashboard_refresh", "request", "")
	defer func() {
		s.client.emit(ctx, EventOperationFinished, "dashboard_refresh", "complete", observerOutcome(resultErr))
	}()
	if err := s.mu.LockContext(ctx); err != nil {
		return wrapError(CodeNetwork, "dashboard refresh was canceled while waiting for session lock", true, err)
	}
	defer s.mu.Unlock()
	if s.closed {
		return newError(CodeInvalidArgument, "dashboard session is closed", false, nil)
	}
	_, err := s.fetchHomeLocked(ctx)
	return err
}

// ListSessions returns the currently online sessions for the authenticated account.
func (s *DashboardSession) ListSessions(ctx context.Context) (sessions []OnlineSession, resultErr error) {
	if err := validateDashboardSession(s, ctx); err != nil {
		return nil, err
	}
	s.client.emit(ctx, EventOperationStarted, "session_list", "request", "")
	defer func() {
		s.client.emit(ctx, EventOperationFinished, "session_list", "complete", observerOutcome(resultErr))
	}()
	if err := s.mu.LockContext(ctx); err != nil {
		return nil, wrapError(CodeNetwork, "session list was canceled while waiting for session lock", true, err)
	}
	defer s.mu.Unlock()
	if s.closed {
		return nil, newError(CodeInvalidArgument, "dashboard session is closed", false, nil)
	}
	snapshot, err := s.snapshotLocked(ctx)
	if err != nil {
		return nil, err
	}
	return convertOnlineSessions(snapshot.Devices), nil
}

// AccountSummary returns the authenticated account identity, current package
// usage, and online session count.
func (s *DashboardSession) AccountSummary(ctx context.Context) (summary AccountSummary, resultErr error) {
	if err := validateDashboardSession(s, ctx); err != nil {
		return AccountSummary{}, err
	}
	s.client.emit(ctx, EventOperationStarted, "account_summary", "request", "")
	defer func() {
		s.client.emit(ctx, EventOperationFinished, "account_summary", "complete", observerOutcome(resultErr))
	}()
	if err := s.mu.LockContext(ctx); err != nil {
		return AccountSummary{}, wrapError(CodeNetwork, "account summary was canceled while waiting for session lock", true, err)
	}
	defer s.mu.Unlock()
	if s.closed {
		return AccountSummary{}, newError(CodeInvalidArgument, "dashboard session is closed", false, nil)
	}
	snapshot, err := s.snapshotLocked(ctx)
	if err != nil {
		return AccountSummary{}, err
	}
	return AccountSummary{
		Identity: AccountIdentity{
			Username: snapshot.Basic.Username,
			Name:     snapshot.Basic.Name,
		},
		Package: PackageSummary{
			UsedTrafficBytes:    snapshot.Package.UsedTrafficBytes,
			UsedDurationSeconds: snapshot.Package.UsedDurationSeconds,
			PackageCost:         &Money{Currency: "CNY", MinorUnits: snapshot.Package.PackageCostMinor},
			Balance:             &Money{Currency: "CNY", MinorUnits: snapshot.Package.BalanceMinor},
			Overdue:             snapshot.Package.Overdue,
		},
		OnlineSessionCount: len(snapshot.Devices),
		ObservedAt:         s.cachedAt,
	}, nil
}

// KickSessions terminates each specified online session ID sequentially.
// Individual failures are recorded per item without aborting remaining IDs; if
// any item fails, the returned error carries the first failure's stable code.
func (s *DashboardSession) KickSessions(ctx context.Context, sessionIDs []string) (result SessionKickResult, resultErr error) {
	if err := validateDashboardSession(s, ctx); err != nil {
		return SessionKickResult{}, err
	}
	ids, err := validateSessionIDs(sessionIDs)
	if err != nil {
		return SessionKickResult{}, err
	}
	s.client.emit(ctx, EventOperationStarted, "session_kick", "request", "")
	defer func() {
		s.client.emit(ctx, EventOperationFinished, "session_kick", "complete", observerOutcome(resultErr))
	}()
	if err := s.mu.LockContext(ctx); err != nil {
		return SessionKickResult{}, wrapError(CodeNetwork, "session kick was canceled while waiting for session lock", true, err)
	}
	defer s.mu.Unlock()
	if s.closed {
		return SessionKickResult{}, newError(CodeInvalidArgument, "dashboard session is closed", false, nil)
	}
	return s.kickIDsLocked(ctx, ids)
}

// KickAllSessions terminates all online sessions currently reported on the
// dashboard. When no sessions are online it succeeds with an empty result.
func (s *DashboardSession) KickAllSessions(ctx context.Context) (result SessionKickResult, resultErr error) {
	if err := validateDashboardSession(s, ctx); err != nil {
		return SessionKickResult{}, err
	}
	s.client.emit(ctx, EventOperationStarted, "session_kick", "request", "")
	defer func() {
		s.client.emit(ctx, EventOperationFinished, "session_kick", "complete", observerOutcome(resultErr))
	}()
	if err := s.mu.LockContext(ctx); err != nil {
		return SessionKickResult{}, wrapError(CodeNetwork, "session kick was canceled while waiting for session lock", true, err)
	}
	defer s.mu.Unlock()
	if s.closed {
		return SessionKickResult{}, newError(CodeInvalidArgument, "dashboard session is closed", false, nil)
	}
	snapshot, err := s.snapshotLocked(ctx)
	if err != nil {
		return SessionKickResult{}, err
	}
	if len(snapshot.Devices) == 0 {
		return SessionKickResult{Items: []SessionKickItem{}}, nil
	}
	ids := make([]string, 0, len(snapshot.Devices))
	for _, device := range snapshot.Devices {
		ids = append(ids, device.ID)
	}
	return s.kickIDsLocked(ctx, ids)
}

// ListUsageHistory returns one page of historical network usage records.
func (s *DashboardSession) ListUsageHistory(ctx context.Context, req PageRequest) (records []UsageRecord, resultErr error) {
	if err := validateDashboardSession(s, ctx); err != nil {
		return nil, err
	}
	page, err := normalizePage(req)
	if err != nil {
		return nil, err
	}
	s.client.emit(ctx, EventOperationStarted, "account_usage", "request", "")
	defer func() {
		s.client.emit(ctx, EventOperationFinished, "account_usage", "complete", observerOutcome(resultErr))
	}()
	if err := s.mu.LockContext(ctx); err != nil {
		return nil, wrapError(CodeNetwork, "usage history query was canceled while waiting for session lock", true, err)
	}
	defer s.mu.Unlock()
	if s.closed {
		return nil, newError(CodeInvalidArgument, "dashboard session is closed", false, nil)
	}
	data, err := s.fetchLogPageLocked(ctx, dashboardUsageLogPath, page)
	if err != nil {
		return nil, err
	}
	parsed, parseErr := dashboard.ParseUsageLog(data)
	if parseErr != nil {
		if errors.Is(parseErr, dashboard.ErrAuthRequired) {
			return nil, newError(CodeAuthentication, "dashboard session requires authentication", false, nil)
		}
		return nil, protocolError("dashboard_log", "dashboard usage log format is not recognized")
	}
	out := make([]UsageRecord, 0, len(parsed))
	for _, item := range parsed {
		out = append(out, UsageRecord{
			StartedAt:       item.StartedAt,
			EndedAt:         item.EndedAt,
			IP:              item.IP,
			TrafficBytes:    item.TrafficBytes,
			DurationSeconds: item.DurationSeconds,
		})
	}
	return out, nil
}

// ListBills returns one page of historical settlement bills.
func (s *DashboardSession) ListBills(ctx context.Context, req PageRequest) (records []BillRecord, resultErr error) {
	if err := validateDashboardSession(s, ctx); err != nil {
		return nil, err
	}
	page, err := normalizePage(req)
	if err != nil {
		return nil, err
	}
	s.client.emit(ctx, EventOperationStarted, "account_bills", "request", "")
	defer func() {
		s.client.emit(ctx, EventOperationFinished, "account_bills", "complete", observerOutcome(resultErr))
	}()
	if err := s.mu.LockContext(ctx); err != nil {
		return nil, wrapError(CodeNetwork, "bills query was canceled while waiting for session lock", true, err)
	}
	defer s.mu.Unlock()
	if s.closed {
		return nil, newError(CodeInvalidArgument, "dashboard session is closed", false, nil)
	}
	data, err := s.fetchLogPageLocked(ctx, dashboardBillLogPath, page)
	if err != nil {
		return nil, err
	}
	parsed, parseErr := dashboard.ParseBillLog(data)
	if parseErr != nil {
		if errors.Is(parseErr, dashboard.ErrAuthRequired) {
			return nil, newError(CodeAuthentication, "dashboard session requires authentication", false, nil)
		}
		return nil, protocolError("dashboard_log", "dashboard bill log format is not recognized")
	}
	out := make([]BillRecord, 0, len(parsed))
	for _, item := range parsed {
		out = append(out, BillRecord{
			ID:              item.ID,
			Cost:            &Money{Currency: "CNY", MinorUnits: item.CostMinor},
			TrafficBytes:    item.TrafficBytes,
			DurationSeconds: item.DurationSeconds,
			Date:            item.Date,
		})
	}
	return out, nil
}

// ListRecharges returns one page of read-only recharge/payment history records.
func (s *DashboardSession) ListRecharges(ctx context.Context, req PageRequest) (records []RechargeRecord, resultErr error) {
	if err := validateDashboardSession(s, ctx); err != nil {
		return nil, err
	}
	page, err := normalizePage(req)
	if err != nil {
		return nil, err
	}
	s.client.emit(ctx, EventOperationStarted, "account_recharges", "request", "")
	defer func() {
		s.client.emit(ctx, EventOperationFinished, "account_recharges", "complete", observerOutcome(resultErr))
	}()
	if err := s.mu.LockContext(ctx); err != nil {
		return nil, wrapError(CodeNetwork, "recharges query was canceled while waiting for session lock", true, err)
	}
	defer s.mu.Unlock()
	if s.closed {
		return nil, newError(CodeInvalidArgument, "dashboard session is closed", false, nil)
	}
	data, err := s.fetchLogPageLocked(ctx, dashboardPayLogPath, page)
	if err != nil {
		return nil, err
	}
	parsed, parseErr := dashboard.ParseRechargeLog(data)
	if parseErr != nil {
		if errors.Is(parseErr, dashboard.ErrAuthRequired) {
			return nil, newError(CodeAuthentication, "dashboard session requires authentication", false, nil)
		}
		return nil, protocolError("dashboard_log", "dashboard recharge log format is not recognized")
	}
	out := make([]RechargeRecord, 0, len(parsed))
	for _, item := range parsed {
		out = append(out, RechargeRecord{
			ID:     item.ID,
			Amount: &Money{Currency: "CNY", MinorUnits: item.AmountMinor},
			PaidAt: item.PaidAt,
		})
	}
	return out, nil
}

func (s *DashboardSession) fetchLogPageLocked(ctx context.Context, path string, page int) ([]byte, error) {
	target := s.client.dashboardURL(path)
	query := target.Query()
	query.Set("page", strconv.Itoa(page))
	query.Set("per-page", dashboardLogPerPage)
	target.RawQuery = query.Encode()
	return s.fetchReportLocked(ctx, target)
}

func (s *DashboardSession) fetchReportLocked(ctx context.Context, target *url.URL) ([]byte, error) {
	authRedirect := false
	httpClient := s.client.newHTTPClient(s.client.dashboardHomeRedirectPolicy(&authRedirect))
	httpClient.Jar = s.jar

	data, resp, err := s.client.doDashboardRequest(ctx, httpClient, http.MethodGet, target, nil, "", htmlResponseLimit, "dashboard_log")
	if resp != nil && resp.StatusCode == http.StatusTooManyRequests {
		delay := dashboardRetryDelay(resp.Header.Get("Retry-After"), s.client.now())
		return nil, &Error{Code: CodeNetwork, Message: "dashboard page rate limited", Retryable: true, Cause: dashboardThrottle(delay)}
	}
	if authRedirect {
		return nil, newError(CodeAuthentication, "dashboard session requires authentication", false, nil)
	}
	if err != nil {
		return nil, err
	}
	return data, nil
}

func normalizePage(req PageRequest) (int, error) {
	if req.Page < 0 {
		return 0, newError(CodeInvalidArgument, "page must be a positive integer", false, nil)
	}
	if req.Page == 0 {
		return 1, nil
	}
	return req.Page, nil
}

func (s *DashboardSession) snapshotLocked(ctx context.Context) (*dashboard.HomeSnapshot, error) {
	if s.cached != nil {
		return s.cached, nil
	}
	return s.fetchHomeLocked(ctx)
}

func (s *DashboardSession) fetchHomeLocked(ctx context.Context) (*dashboard.HomeSnapshot, error) {
	invalidate := func() {
		s.cached = nil
		s.cachedAt = time.Time{}
	}
	homeURL := s.client.dashboardURL(dashboardHomePath)
	authRedirect := false
	httpClient := s.client.newHTTPClient(s.client.dashboardHomeRedirectPolicy(&authRedirect))
	httpClient.Jar = s.jar

	data, _, err := s.client.doDashboardRequest(ctx, httpClient, http.MethodGet, homeURL, nil, "", htmlResponseLimit, "dashboard_home")
	if authRedirect {
		invalidate()
		return nil, newError(CodeAuthentication, "dashboard session requires authentication", false, nil)
	}
	if err != nil {
		invalidate()
		return nil, err
	}
	snapshot, parseErr := dashboard.ParseHome(data)
	if parseErr != nil {
		invalidate()
		if errors.Is(parseErr, dashboard.ErrAuthRequired) {
			return nil, newError(CodeAuthentication, "dashboard session requires authentication", false, nil)
		}
		return nil, protocolError("dashboard_home", "dashboard home page format is not recognized")
	}
	if snapshot.Basic.Username != s.expectedUsername {
		invalidate()
		mismatch := newError(CodeAuthentication, "dashboard authenticated a different account", false, nil)
		mismatch.Details.ExpectedUser = s.expectedUsername
		mismatch.Details.ActualUser = snapshot.Basic.Username
		return nil, mismatch
	}
	s.cached = &snapshot
	s.cachedAt = s.client.now().UTC()
	return s.cached, nil
}

func (s *DashboardSession) kickIDsLocked(ctx context.Context, ids []string) (SessionKickResult, error) {
	result := SessionKickResult{
		Items: make([]SessionKickItem, 0, len(ids)),
	}
	var firstErr error
	for _, sid := range ids {
		if err := ctx.Err(); err != nil {
			cancelErr := wrapError(CodeNetwork, "session kick was canceled", true, err)
			return result, cancelErr
		}
		err := s.kickOneLocked(ctx, sid)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return result, err
			}
			itemErr := toPublicError(err)
			result.Items = append(result.Items, SessionKickItem{
				SessionID: sid,
				Outcome:   KickOutcomeFailed,
				Error:     itemErr,
			})
			result.Failed++
			if firstErr == nil {
				firstErr = itemErr
			}
			continue
		}
		result.Items = append(result.Items, SessionKickItem{
			SessionID: sid,
			Outcome:   KickOutcomeKicked,
		})
		result.Succeeded++
	}
	return result, firstErr
}

func (s *DashboardSession) kickOneLocked(ctx context.Context, sid string) error {
	var csrfToken string
	if s.cached != nil && s.cached.CSRFToken != "" {
		csrfToken = s.cached.CSRFToken
		// Consume the cached snapshot so every subsequent kick fetches a fresh CSRF token.
		s.cached = nil
	} else {
		snapshot, err := s.fetchHomeLocked(ctx)
		if err != nil {
			return err
		}
		csrfToken = snapshot.CSRFToken
		s.cached = nil
	}

	encodedForm, err := dashboard.EncodeKickForm(csrfToken)
	if err != nil {
		return protocolError("dashboard_kick", "dashboard CSRF token is invalid")
	}

	kickURL := s.client.dashboardURL(dashboardKickPath)
	query := kickURL.Query()
	query.Set("id", sid)
	kickURL.RawQuery = query.Encode()

	authRedirect := false
	httpClient := s.client.newHTTPClient(s.client.dashboardHomeRedirectPolicy(&authRedirect))
	httpClient.Jar = s.jar

	referer := s.client.dashboardURL(dashboardRefererDir).String()
	data, _, reqErr := s.client.doDashboardRequest(
		ctx, httpClient, http.MethodPost, kickURL,
		strings.NewReader(encodedForm), referer, htmlResponseLimit, "dashboard_kick",
	)
	if authRedirect {
		return newError(CodeAuthentication, "dashboard session requires authentication", false, nil)
	}
	if reqErr != nil {
		return reqErr
	}
	if parseErr := dashboard.ParseKickResponse(data); parseErr != nil {
		switch {
		case errors.Is(parseErr, dashboard.ErrAuthRequired):
			return newError(CodeAuthentication, "dashboard session requires authentication", false, nil)
		case errors.Is(parseErr, dashboard.ErrKickRejected):
			return newError(CodeAuthentication, "dashboard rejected session termination", false, nil)
		default:
			return protocolError("dashboard_kick", "dashboard kick response is not recognized")
		}
	}
	return nil
}

type dashboardTicketCapture struct {
	ticket string
}

func (c *Client) authenticateDashboardCAS(
	ctx context.Context,
	jar http.CookieJar,
	request DashboardAuthRequest,
	casPageURL *url.URL,
	pageData []byte,
	defaultService *url.URL,
) error {
	serviceURL := defaultService
	if rawService := casPageURL.Query().Get("service"); rawService != "" {
		parsed, err := url.Parse(rawService)
		if err != nil || !sameDashboardServiceURL(parsed, c.endpoints.dashboard) {
			return protocolError("dashboard_sso", "dashboard CAS service parameter is invalid")
		}
		serviceURL = parsed
	}

	page, err := cas.ParsePage(casPageURL, pageData)
	if err != nil {
		return protocolError("cas_login", "CAS login page could not be parsed")
	}
	if page.Challenge != cas.ChallengeNone {
		return c.challengeErrorFor(ctx, "dashboard", request.Method, page.Challenge)
	}

	switch request.Method {
	case AuthMethodPassword:
		scriptClient := c.newHTTPClient(nil)
		scriptClient.Jar = jar
		action, form, prepErr := c.prepareCASPasswordSubmission(
			ctx, scriptClient, request.ExpectedUsername, CredentialPurposeDashboard, request.Credentials, page, pageData,
		)
		if prepErr != nil {
			return prepErr
		}
		capture := &dashboardTicketCapture{}
		postClient := c.newHTTPClient(c.dashboardCASRedirectPolicy(serviceURL, capture))
		postClient.Jar = jar
		postData, postResp, postErr := c.doDashboardCASRequest(
			ctx, postClient, http.MethodPost, action,
			strings.NewReader(form.Encode()), capture, "dashboard_sso",
		)
		if postErr != nil {
			return postErr
		}
		if capture.ticket != "" {
			return c.exchangeDashboardTicket(ctx, jar, capture.ticket)
		}
		postFinalURL := action
		if postResp != nil && postResp.Request != nil && postResp.Request.URL != nil {
			postFinalURL = postResp.Request.URL
		}
		if sameHTTPSOrigin(postFinalURL, c.endpoints.casLogin) {
			challenge, challengeErr := detectAuthenticationChallenge(postData, "cas_login")
			if challengeErr != nil {
				return challengeErr
			}
			if challenge != cas.ChallengeNone {
				return c.challengeErrorFor(ctx, "dashboard", request.Method, challenge)
			}
			authFailure, failureErr := cas.ClassifyAuthenticationFailure(postData)
			if failureErr != nil {
				return protocolError("cas_login", "CAS authentication response is not recognized")
			}
			if authFailure != cas.NoFailure {
				return casRejection(authFailure)
			}
			return protocolError("cas_login", "CAS did not complete dashboard single sign-on")
		}
		return protocolError("dashboard_sso", "dashboard SSO redirected to an unexpected destination")

	case AuthMethodTerminalQR, AuthMethodSMS:
		pollClient := c.newHTTPClient(nil)
		pollClient.Jar = jar
		var (
			rawRedirect string
			authErr     error
		)
		if request.Method == AuthMethodSMS {
			rawRedirect, authErr = c.authenticateCASSMS(ctx, pollClient, "dashboard", request.Method, request.ExpectedUsername, serviceURL, request.SMSInteractions)
		} else {
			rawRedirect, authErr = c.pollCASQR(ctx, pollClient, "dashboard", request.Method, request.QRProvider, serviceURL, page, request.Interactions)
		}
		if authErr != nil {
			return authErr
		}
		target, parseErr := url.Parse(rawRedirect)
		if parseErr != nil || strings.Contains(rawRedirect, "#") || target.User != nil {
			return protocolError("cas_qr", "QR confirmation returned an invalid redirect")
		}
		if sameDashboardCallbackTarget(target, serviceURL) {
			ticket, ticketErr := validatedDashboardTicket(target)
			if ticketErr != nil {
				return ticketErr
			}
			return c.exchangeDashboardTicket(ctx, jar, ticket)
		}
		if !target.IsAbs() {
			target = c.endpoints.casLogin.ResolveReference(target)
		}
		if !sameHTTPSOrigin(target, c.endpoints.casLogin) || target.Query().Get("ticket") != "" {
			return protocolError("cas_qr", "QR confirmation returned an unexpected redirect")
		}
		capture := &dashboardTicketCapture{}
		confirmClient := c.newHTTPClient(c.dashboardCASRedirectPolicy(serviceURL, capture))
		confirmClient.Jar = jar
		confirmData, confirmResp, confirmErr := c.doDashboardCASRequest(
			ctx, confirmClient, http.MethodGet, target, nil, capture, "dashboard_sso",
		)
		if confirmErr != nil {
			return confirmErr
		}
		if capture.ticket != "" {
			return c.exchangeDashboardTicket(ctx, jar, capture.ticket)
		}
		confirmFinalURL := target
		if confirmResp != nil && confirmResp.Request != nil && confirmResp.Request.URL != nil {
			confirmFinalURL = confirmResp.Request.URL
		}
		if sameHTTPSOrigin(confirmFinalURL, c.endpoints.casLogin) {
			confirmPage, pageErr := cas.ParsePage(confirmFinalURL, confirmData)
			if pageErr != nil {
				return protocolError("cas_qr", "QR confirmation page could not be parsed")
			}
			if confirmPage.Challenge != cas.ChallengeNone {
				return c.challengeErrorFor(ctx, "dashboard", request.Method, confirmPage.Challenge)
			}
			return protocolError("cas_qr", "QR confirmation did not complete dashboard single sign-on")
		}
		return protocolError("dashboard_sso", "QR confirmation redirected to an unexpected destination")

	default:
		return newError(CodeUnsupported, "authentication method is not supported", false, nil)
	}
}

func (c *Client) exchangeDashboardTicket(ctx context.Context, jar http.CookieJar, ticket string) error {
	exchangeURL := c.dashboardURL(dashboardSSOPath)
	query := exchangeURL.Query()
	query.Set("ticket", ticket)
	exchangeURL.RawQuery = query.Encode()

	authRedirect := false
	stoppedAtHTTPHome := false
	exchangeClient := c.newHTTPClient(func(request *http.Request, via []*http.Request) error {
		if len(via) > 5 {
			return errRedirectRejected
		}
		target := request.URL
		if sameHTTPSOrigin(target, c.endpoints.casLogin) {
			authRedirect = true
			return http.ErrUseLastResponse
		}
		if sameHTTPSOrigin(target, c.endpoints.dashboard) {
			lowerPath := strings.ToLower(target.Path)
			if strings.Contains(lowerPath, "/site/login") {
				authRedirect = true
				return http.ErrUseLastResponse
			}
			return nil
		}
		// Never follow a plain-HTTP post-exchange redirect; stop cleanly when
		// it points back to the dashboard host without a ticket so the caller
		// proceeds to fetch /home over HTTPS.
		if target != nil && target.Scheme == "http" && target.User == nil &&
			sameHost(target, c.endpoints.dashboard) && target.Query().Get("ticket") == "" {
			stoppedAtHTTPHome = true
			return http.ErrUseLastResponse
		}
		return errRedirectRejected
	})
	exchangeClient.Jar = jar

	if err := requireHTTPS(exchangeURL); err != nil {
		return protocolError("dashboard_sso", err.Error())
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, exchangeURL.String(), http.NoBody)
	if err != nil {
		return wrapError(CodeInvalidArgument, "could not construct dashboard request", false, err)
	}
	resp, err := exchangeClient.Do(req)
	if err != nil {
		if errors.Is(err, errRedirectRejected) {
			return protocolError("dashboard_sso", "dashboard attempted an unexpected redirect")
		}
		return wrapError(CodeNetwork, "dashboard request failed", true, err)
	}
	defer resp.Body.Close()
	if _, readErr := securetransport.ReadAll(resp.Body, htmlResponseLimit); readErr != nil {
		if errors.Is(readErr, securetransport.ErrResponseTooLarge) {
			return protocolError("dashboard_sso", "dashboard response exceeded the safe limit")
		}
		return wrapError(CodeNetwork, "could not read dashboard response", true, readErr)
	}
	if authRedirect {
		return newError(CodeAuthentication, "dashboard rejected CAS ticket exchange", false, nil)
	}
	if stoppedAtHTTPHome && resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return nil
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return newError(CodeAuthentication, "dashboard rejected CAS ticket exchange", false, nil)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return newError(CodeNetwork, "dashboard returned an unexpected HTTP status", resp.StatusCode >= 500, nil)
	}
	return nil
}

func (c *Client) dashboardCASRedirectPolicy(serviceURL *url.URL, capture *dashboardTicketCapture) func(*http.Request, []*http.Request) error {
	return func(request *http.Request, via []*http.Request) error {
		if len(via) > 10 {
			return errRedirectRejected
		}
		target := request.URL
		if sameDashboardCallbackTarget(target, serviceURL) {
			ticket, err := validatedDashboardTicket(target)
			if err != nil {
				return errRedirectRejected
			}
			capture.ticket = ticket
			return http.ErrUseLastResponse
		}
		if target.Query().Get("ticket") != "" {
			return errRedirectRejected
		}
		if sameHTTPSOrigin(target, c.endpoints.casLogin) {
			return nil
		}
		return errRedirectRejected
	}
}

func (c *Client) doDashboardCASRequest(
	ctx context.Context,
	client *http.Client,
	method string,
	target *url.URL,
	body io.Reader,
	capture *dashboardTicketCapture,
	protocolPart string,
) ([]byte, *http.Response, error) {
	if err := requireHTTPS(target); err != nil {
		return nil, nil, protocolError(protocolPart, err.Error())
	}
	var bodyReader io.Reader = http.NoBody
	if body != nil {
		bodyReader = body
	}
	req, err := http.NewRequestWithContext(ctx, method, target.String(), bodyReader)
	if err != nil {
		return nil, nil, wrapError(CodeInvalidArgument, "could not construct CAS request", false, err)
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, errRedirectRejected) {
			return nil, nil, protocolError(protocolPart, "CAS attempted an unexpected redirect")
		}
		return nil, nil, wrapError(CodeNetwork, "CAS request failed", true, err)
	}
	defer resp.Body.Close()
	data, readErr := securetransport.ReadAll(resp.Body, htmlResponseLimit)
	if readErr != nil {
		if errors.Is(readErr, securetransport.ErrResponseTooLarge) {
			return nil, resp, protocolError(protocolPart, "CAS response exceeded the safe limit")
		}
		return nil, resp, wrapError(CodeNetwork, "could not read CAS response", true, readErr)
	}
	if capture.ticket == "" && (resp.StatusCode < 200 || resp.StatusCode >= 300) {
		return nil, resp, newError(CodeNetwork, "CAS returned an unexpected HTTP status", resp.StatusCode >= 500, nil)
	}
	return data, resp, nil
}

func sameDashboardServiceURL(target, dashboardEndpoint *url.URL) bool {
	if target == nil || dashboardEndpoint == nil || target.User != nil || target.Fragment != "" || target.Opaque != "" {
		return false
	}
	if target.Scheme != "https" && target.Scheme != "http" {
		return false
	}
	if !sameHost(target, dashboardEndpoint) {
		return false
	}
	return target.EscapedPath() == dashboardSSOPath && target.RawQuery == ""
}

func sameDashboardCallbackTarget(target, serviceURL *url.URL) bool {
	if target == nil || serviceURL == nil || target.User != nil || target.Fragment != "" || target.Opaque != "" {
		return false
	}
	if target.Scheme != "https" && target.Scheme != "http" {
		return false
	}
	return sameHost(target, serviceURL) && target.EscapedPath() == serviceURL.EscapedPath()
}

func validatedDashboardTicket(target *url.URL) (string, error) {
	query, err := url.ParseQuery(target.RawQuery)
	if err != nil {
		return "", protocolError("dashboard_sso", "dashboard CAS redirect contains an invalid query")
	}
	if len(query) != 1 || len(query["ticket"]) != 1 {
		return "", protocolError("dashboard_sso", "dashboard CAS redirect contains unexpected parameters")
	}
	ticket := query.Get("ticket")
	if ticket == "" || len(ticket) > 4096 || strings.ContainsAny(ticket, "\r\n\t ") {
		return "", protocolError("dashboard_sso", "dashboard CAS redirect is missing a valid ticket")
	}
	return ticket, nil
}

func (c *Client) dashboardSSORedirectPolicy() func(*http.Request, []*http.Request) error {
	return func(request *http.Request, via []*http.Request) error {
		if len(via) > 10 {
			return errRedirectRejected
		}
		target := request.URL
		if sameHTTPSOrigin(target, c.endpoints.dashboard) || sameHTTPSOrigin(target, c.endpoints.casLogin) {
			return nil
		}
		return errRedirectRejected
	}
}

func (c *Client) dashboardHomeRedirectPolicy(authRedirect *bool) func(*http.Request, []*http.Request) error {
	return func(request *http.Request, via []*http.Request) error {
		if len(via) > 5 {
			return errRedirectRejected
		}
		target := request.URL
		if sameHTTPSOrigin(target, c.endpoints.casLogin) {
			if authRedirect != nil {
				*authRedirect = true
			}
			return http.ErrUseLastResponse
		}
		if sameHTTPSOrigin(target, c.endpoints.dashboard) {
			lowerPath := strings.ToLower(target.Path)
			if strings.Contains(lowerPath, "/site/login") || strings.Contains(lowerPath, "/sso/") {
				if authRedirect != nil {
					*authRedirect = true
				}
				return http.ErrUseLastResponse
			}
			return nil
		}
		return errRedirectRejected
	}
}

func (c *Client) doDashboardRequest(
	ctx context.Context,
	client *http.Client,
	method string,
	target *url.URL,
	body io.Reader,
	referer string,
	limit int64,
	protocolPart string,
) ([]byte, *http.Response, error) {
	if err := requireHTTPS(target); err != nil {
		return nil, nil, protocolError(protocolPart, err.Error())
	}
	var bodyReader io.Reader = http.NoBody
	if body != nil {
		bodyReader = body
	}
	req, err := http.NewRequestWithContext(ctx, method, target.String(), bodyReader)
	if err != nil {
		return nil, nil, wrapError(CodeInvalidArgument, "could not construct dashboard request", false, err)
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, errRedirectRejected) {
			return nil, nil, protocolError(protocolPart, "dashboard attempted an unexpected redirect")
		}
		return nil, nil, wrapError(CodeNetwork, "dashboard request failed", true, err)
	}
	defer resp.Body.Close()
	data, readErr := securetransport.ReadAll(resp.Body, limit)
	if readErr != nil {
		if errors.Is(readErr, securetransport.ErrResponseTooLarge) {
			return nil, resp, protocolError(protocolPart, "dashboard response exceeded the safe limit")
		}
		return nil, resp, wrapError(CodeNetwork, "could not read dashboard response", true, readErr)
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, resp, newError(CodeAuthentication, "dashboard rejected the request", false, nil)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, resp, newError(CodeNetwork, "dashboard returned an unexpected HTTP status", resp.StatusCode >= 500, nil)
	}
	return data, resp, nil
}

func (c *Client) dashboardURL(path string) *url.URL {
	base := cloneURL(c.endpoints.dashboard)
	base.Path = path
	base.RawPath = ""
	base.RawQuery = ""
	base.Fragment = ""
	return base
}

func sameHTTPSOrigin(target, expected *url.URL) bool {
	return target != nil && expected != nil &&
		target.Scheme == "https" && target.User == nil && sameHost(target, expected)
}

func protocolError(part, message string) *Error {
	err := newError(CodeProtocolChanged, message, false, nil)
	err.Details.ProtocolPart = part
	return err
}

func normalizeDashboardAuthRequest(request DashboardAuthRequest) (DashboardAuthRequest, error) {
	request.ExpectedUsername = strings.TrimSpace(request.ExpectedUsername)
	if request.ExpectedUsername == "" {
		return DashboardAuthRequest{}, newError(CodeInvalidArgument, "expected username is required", false, nil)
	}
	if request.Method == "" {
		request.Method = AuthMethodPassword
	}
	if request.Method != AuthMethodPassword && request.Method != AuthMethodTerminalQR && request.Method != AuthMethodSMS {
		return DashboardAuthRequest{}, newError(CodeUnsupported, "authentication method is not supported", false, nil)
	}
	if request.QRProvider != "" && request.QRProvider != QRProviderWeChat && request.QRProvider != QRProviderNEU {
		return DashboardAuthRequest{}, newError(CodeInvalidArgument, "invalid QR provider", false, nil)
	}
	return request, nil
}

func validateDashboardSession(s *DashboardSession, ctx context.Context) error {
	if s == nil || s.client == nil || s.mu.token == nil {
		return newError(CodeInvalidArgument, "dashboard session must be created with OpenDashboard", false, nil)
	}
	return validatePublicCall(s.client, ctx)
}

func validateSessionIDs(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, newError(CodeInvalidArgument, "at least one session ID is required", false, nil)
	}
	ids := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, entry := range raw {
		id := strings.TrimSpace(entry)
		if !dashboard.ValidSessionID(id) {
			return nil, newError(CodeInvalidArgument, "session ID must contain only digits", false, nil)
		}
		if _, duplicate := seen[id]; duplicate {
			return nil, newError(CodeInvalidArgument, "duplicate session ID specified", false, nil)
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return ids, nil
}

func convertOnlineSessions(devices []dashboard.OnlineDevice) []OnlineSession {
	sessions := make([]OnlineSession, 0, len(devices))
	for _, device := range devices {
		sessions = append(sessions, OnlineSession{
			ID:        device.ID,
			IP:        device.IP,
			StartedAt: device.StartedAt,
			Location:  device.Location,
		})
	}
	return sessions
}

func toPublicError(err error) *Error {
	if err == nil {
		return nil
	}
	var sdkErr *Error
	if errors.As(err, &sdkErr) {
		cloned := *sdkErr
		cloned.Cause = contextSentinel(sdkErr.Cause)
		return &cloned
	}
	return newError(CodeOf(err), "operation failed", false, err)
}

// Limit hints are normalized at the protocol boundary. Never include the
// server's header or response text in an error returned to callers.
type dashboardThrottle time.Duration

func (d dashboardThrottle) Error() string             { return "dashboard page rate limited" }
func (d dashboardThrottle) RetryAfter() time.Duration { return time.Duration(d) }
func dashboardRetryDelay(value string, now time.Time) time.Duration {
	const limit = 24 * time.Hour
	value = strings.TrimSpace(value)
	if value != "" && value[0] >= '0' && value[0] <= '9' {
		// Saturate while parsing, but still check every digit for malformed input.
		var delay time.Duration
		for _, c := range value {
			if c < '0' || c > '9' {
				return time.Minute
			}
			delay = min(limit, delay*10+time.Duration(c-'0')*time.Second)
		}
		if delay > 0 {
			return delay
		}
	} else if t, err := http.ParseTime(value); err == nil && t.After(now) {
		return min(limit, t.Sub(now))
	}
	return time.Minute
}
