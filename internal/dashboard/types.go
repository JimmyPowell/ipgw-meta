package dashboard

import (
	"errors"
	"net/netip"
	"time"
)

var (
	// ErrUnrecognized reports a structural or semantic drift in dashboard HTML
	// or responses. Callers must fail closed with CodeProtocolChanged.
	ErrUnrecognized = errors.New("dashboard: unrecognized response")

	// ErrAuthRequired reports that the dashboard returned a login page or
	// otherwise indicated that the session is no longer authenticated.
	ErrAuthRequired = errors.New("dashboard: authentication required")

	// ErrKickRejected reports a recognized business rejection from the
	// dashboard kick endpoint.
	ErrKickRejected = errors.New("dashboard: kick rejected")
)

type BasicInfo struct {
	Username string
	Name     string
}

type PackageInfo struct {
	TrafficUnit         string
	TrafficDecimals     int
	UsedTrafficBytes    int64
	UsedDurationSeconds int64
	PackageCostMinor    int64
	BalanceMinor        int64
	Overdue             bool
}

type OnlineDevice struct {
	ID        string
	IP        netip.Addr
	StartedAt time.Time
	Location  string
}

type HomeSnapshot struct {
	CSRFToken string
	Basic     BasicInfo
	Package   PackageInfo
	Devices   []OnlineDevice
}

type UsageRecord struct {
	StartedAt       time.Time
	EndedAt         time.Time
	IP              netip.Addr
	TrafficBytes    int64
	DurationSeconds int64
}

type BillRecord struct {
	ID              string
	CostMinor       int64
	TrafficBytes    int64
	DurationSeconds int64
	Date            string
}

type RechargeRecord struct {
	ID          string
	AmountMinor int64
	PaidAt      time.Time
}
