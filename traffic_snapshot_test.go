package ipgw

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestTrafficComparisons(t *testing.T) {
	t0 := time.Date(2026, 12, 31, 15, 59, 0, 0, time.UTC)
	a := newTrafficSnapshot("one", "package", t0, 100)
	b := newTrafficSnapshot("one", "package", t0.Add(time.Second), 130)
	if d, err := CompareTrafficSnapshots(a, b); err != nil || d.Increase != 30 || !d.Approximate {
		t.Fatal(d, err)
	}
	for _, bad := range []TrafficSnapshot{
		a, newTrafficSnapshot("two", "package", b.ObservedAt, 140), newTrafficSnapshot("one", "gateway", b.ObservedAt, 140),
		newTrafficSnapshot("one", "package", t0.Add(time.Minute), 140), newTrafficSnapshot("one", "package", b.ObservedAt, 90),
	} {
		if _, err := CompareTrafficSnapshots(a, bad); !IsCode(err, CodeInvalidArgument) {
			t.Fatalf("invalid pair error = %v", err)
		}
	}
	if BillingMonth(t0.Add(time.Minute)) != "2027-01" {
		t.Fatal("wrong campus year")
	}
	if _, ok := (Status{}).TrafficSnapshot(); ok {
		t.Fatal("invented zero")
	}
	b.Bytes = a.Bytes
	if d, err := CompareTrafficSnapshots(a, b); err != nil || d.Increase != 0 {
		t.Fatal("unchanged")
	}
}

func TestDashboardRetryDelay(t *testing.T) {
	now := time.Date(2026, 2, 8, 12, 0, 0, 0, time.UTC)
	for header, want := range map[string]time.Duration{
		" \t120 ": 2 * time.Minute, "": time.Minute, "0": time.Minute,
		"999999": 24 * time.Hour, strings.Repeat("9", 120): 24 * time.Hour,
		strings.Repeat("0", 80) + "42": 42 * time.Second,
		"-1":                           time.Minute, "99999999999999999999999x": time.Minute,
		" \t" + now.Add(3*time.Hour).Format(http.TimeFormat) + " ": 3 * time.Hour,
		now.Add(36 * time.Hour).Format(http.TimeFormat):            24 * time.Hour,
		now.Add(-time.Hour).Format(http.TimeFormat):                time.Minute,
	} {
		if got := dashboardRetryDelay(header, now); got != want {
			t.Errorf("delay for %q = %s, want %s", header, got, want)
		}
	}
}
