package ipgw

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"
)

var billingZone = time.FixedZone("UTC+8", 8*3600)

// BillingMonth returns the campus calendar month containing a reading.
func BillingMonth(t time.Time) string { return t.In(billingZone).Format("2006-01") }

// TrafficSnapshot is a cumulative reading.
// DisplayUnit uses B, decimal KB through TB or binary KiB through TiB when known.
// A nil DisplayDecimals indicates that the upstream precision is unknown. Account is a pseudonym, not a credential.
type TrafficSnapshot struct {
	Account         string    `json:"account"`
	Source          string    `json:"source"`
	ObservedAt      time.Time `json:"observed_at"`
	Period          string    `json:"period"`
	Bytes           int64     `json:"traffic_bytes"`
	DisplayUnit     string    `json:"display_unit,omitempty"`
	DisplayDecimals *int      `json:"display_decimals,omitempty"`
}

func newTrafficSnapshot(user, source string, t time.Time, n int64) TrafficSnapshot {
	key := sha256.Sum256([]byte("\x00account-v1\x00" + user))
	return TrafficSnapshot{Account: hex.EncodeToString(key[:]), Source: source, ObservedAt: t.UTC(), Period: BillingMonth(t), Bytes: n}
}

// TrafficSnapshot reads the authenticated dashboard, reusing its cached observation.
func (s *DashboardSession) TrafficSnapshot(ctx context.Context) (TrafficSnapshot, error) {
	if err := validateDashboardSession(s, ctx); err != nil {
		return TrafficSnapshot{}, err
	}
	if err := s.mu.LockContext(ctx); err != nil {
		return TrafficSnapshot{}, wrapError(CodeNetwork, "snapshot request canceled", true, err)
	}
	defer s.mu.Unlock()
	if s.closed {
		return TrafficSnapshot{}, newError(CodeInvalidArgument, "dashboard session is closed", false, nil)
	}
	data, err := s.snapshotLocked(ctx)
	if err != nil {
		return TrafficSnapshot{}, err
	}
	r := newTrafficSnapshot(data.Basic.Username, "package", s.cachedAt, data.Package.UsedTrafficBytes)
	r.DisplayUnit = data.Package.TrafficUnit
	decimals := data.Package.TrafficDecimals
	r.DisplayDecimals = &decimals
	return r, nil
}

// TrafficSnapshot returns no reading when the gateway did not report usage.
func (s Status) TrafficSnapshot() (TrafficSnapshot, bool) {
	if s.Session != SessionOnline || s.Username == "" || s.Summary == nil || s.Summary.TrafficBytes < 0 || s.ObservedAt.IsZero() {
		return TrafficSnapshot{}, false
	}
	return newTrafficSnapshot(s.Username, "gateway", s.ObservedAt, s.Summary.TrafficBytes), true
}

// TrafficDelta describes changes in observed values, not exact billed usage.
type TrafficDelta struct {
	From        TrafficSnapshot `json:"from"`
	To          TrafficSnapshot `json:"to"`
	Increase    int64           `json:"increase_bytes"`
	Approximate bool            `json:"approximate"`
}

// CompareTrafficSnapshots performs a local comparison without contacting the network.
func CompareTrafficSnapshots(a, b TrafficSnapshot) (TrafficDelta, error) {
	var invalid string
	switch {
	case a.Account == "" || a.Account != b.Account:
		invalid = "account mismatch"
	case a.Source != b.Source || (a.Source != "gateway" && a.Source != "package"):
		invalid = "source mismatch"
	case a.ObservedAt.IsZero() || b.ObservedAt.IsZero() || !b.ObservedAt.After(a.ObservedAt):
		invalid = "invalid observation order"
	case a.Period != BillingMonth(a.ObservedAt) || b.Period != BillingMonth(b.ObservedAt) || a.Period != b.Period:
		invalid = "billing period mismatch"
	case a.Bytes < 0 || b.Bytes < a.Bytes:
		invalid = "invalid or decreasing counter"
	}
	if invalid != "" {
		return TrafficDelta{}, newError(CodeInvalidArgument, invalid, false, nil)
	}
	return TrafficDelta{From: a, To: b, Increase: b.Bytes - a.Bytes, Approximate: true}, nil
}
