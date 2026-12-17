package ipgw

import (
	"context"
	"errors"

	"github.com/UnbalancedCat/ipgw-meta/internal/dashboard"
)

// DailyTraffic is a calendar-day total reported by campus self-service.
// Date is a YYYY-MM-DD date in UTC+8. Absent dates are not zeroes.
type DailyTraffic struct {
	Date         string `json:"date"`
	TrafficBytes int64  `json:"traffic_bytes"`
}

// ListDailyTraffic opens one dashboard session and reads the published daily series.
func (c *Client) ListDailyTraffic(ctx context.Context, auth DashboardAuthRequest) ([]DailyTraffic, error) {
	session, err := c.OpenDashboard(ctx, auth)
	if err != nil {
		return nil, err
	}
	defer session.Close()
	return session.ListDailyTraffic(ctx)
}

// ListDailyTraffic fetches only the available dates. The endpoint does not page.
func (s *DashboardSession) ListDailyTraffic(ctx context.Context) (records []DailyTraffic, resultErr error) {
	if err := validateDashboardSession(s, ctx); err != nil {
		return nil, err
	}
	s.client.emit(ctx, EventOperationStarted, "account_daily", "request", "")
	defer func() {
		s.client.emit(ctx, EventOperationFinished, "account_daily", "complete", observerOutcome(resultErr))
	}()
	if err := s.mu.LockContext(ctx); err != nil {
		return nil, wrapError(CodeNetwork, "dashboard daily statistics request canceled", true, err)
	}
	defer s.mu.Unlock()
	if s.closed {
		return nil, newError(CodeInvalidArgument, "dashboard session is closed", false, nil)
	}
	page, err := s.fetchReportLocked(ctx, s.client.dashboardURL("/statistic/index"))
	if err != nil {
		return nil, err
	}
	samples, err := dashboard.ParseDailySeries(page)
	if errors.Is(err, dashboard.ErrAuthRequired) {
		return nil, newError(CodeAuthentication, "dashboard session requires authentication", false, nil)
	}
	if err != nil {
		return nil, protocolError("dashboard_log", "dashboard daily statistics format is not recognized")
	}
	records = make([]DailyTraffic, 0, len(samples))
	for _, v := range samples {
		records = append(records, DailyTraffic{Date: v.Date, TrafficBytes: v.TrafficBytes})
	}
	return records, nil
}
