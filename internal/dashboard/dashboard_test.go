package dashboard

import (
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"
)

const syntheticHomeHTML = `<!doctype html>
<html>
<head>
  <title>用户自助服务系统</title>
  <meta name="csrf-token" content="SYNTHETIC-CSRF-TOKEN-123==">
</head>
<body>
  <ul class="list-group">
    <li><label>用户名</label>20250001</li>
    <li><label>姓名</label>测试用户</li>
  </ul>
  <table class="table package-table">
    <tbody>
      <tr data-key="0">
        <td data-col-seq="0">1</td>
        <td data-col-seq="1">校园网套餐</td>
        <td data-col-seq="3">12.34G</td>
        <td data-col-seq="4">10:20:30</td>
        <td data-col-seq="6">20.00</td>
        <td data-col-seq="7">55.50</td>
      </tr>
    </tbody>
  </table>
  <table class="table device-table">
    <tbody>
      <tr data-key="987654">
        <td data-col-seq="0">1</td>
        <td data-col-seq="1">10.0.0.10</td>
        <td data-col-seq="3">2026-08-27 12:30:45</td>
        <td data-col-seq="7">浑南校区-无线</td>
        <td data-col-seq="9"><a href="/home/delete?id=987654">下线</a></td>
      </tr>
      <tr data-key="987655">
        <td data-col-seq="0">2</td>
        <td data-col-seq="1">10.0.0.11</td>
        <td data-col-seq="3">2026-08-27 14:00:00</td>
        <td data-col-seq="7">南湖校区-有线</td>
        <td data-col-seq="9"><a href="/home/delete?id=987655">下线</a></td>
      </tr>
    </tbody>
  </table>
</body>
</html>`

func TestParseHomeValid(t *testing.T) {
	snapshot, err := ParseHome([]byte(syntheticHomeHTML))
	if err != nil {
		t.Fatalf("ParseHome() error = %v", err)
	}
	if snapshot.CSRFToken != "SYNTHETIC-CSRF-TOKEN-123==" {
		t.Fatalf("CSRFToken = %q", snapshot.CSRFToken)
	}
	if snapshot.Basic.Username != "20250001" || snapshot.Basic.Name != "测试用户" {
		t.Fatalf("Basic = %#v", snapshot.Basic)
	}
	if snapshot.Package.UsedTrafficBytes != 12340000000 {
		t.Fatalf("UsedTrafficBytes = %d, want 12340000000", snapshot.Package.UsedTrafficBytes)
	}
	if snapshot.Package.UsedDurationSeconds != 10*3600+20*60+30 {
		t.Fatalf("UsedDurationSeconds = %d", snapshot.Package.UsedDurationSeconds)
	}
	if snapshot.Package.PackageCostMinor != 2000 || snapshot.Package.BalanceMinor != 5550 || snapshot.Package.Overdue {
		t.Fatalf("Package = %#v", snapshot.Package)
	}
	if len(snapshot.Devices) != 2 {
		t.Fatalf("len(Devices) = %d, want 2", len(snapshot.Devices))
	}
	wantStart := time.Date(2026, 8, 27, 4, 30, 45, 0, time.UTC)
	if snapshot.Devices[0].ID != "987654" ||
		snapshot.Devices[0].IP != netip.MustParseAddr("10.0.0.10") ||
		!snapshot.Devices[0].StartedAt.Equal(wantStart) ||
		snapshot.Devices[0].Location != "浑南校区-无线" {
		t.Fatalf("Devices[0] = %#v", snapshot.Devices[0])
	}
}

func TestParseHomeEmptyDevicesAndOverdueBalance(t *testing.T) {
	html := `<!doctype html>
<html>
<head><meta name="csrf-token" content="CSRF-EMPTY-1"></head>
<body>
  <ul>
    <li><label>用户名：</label>alice</li>
    <li><label>姓名：</label>Alice</li>
  </ul>
  <table>
    <tr>
      <td data-col-seq="3">512.5 MB</td>
      <td data-col-seq="4">2小时30分</td>
      <td data-col-seq="6">30.00元</td>
      <td data-col-seq="7">-12.34</td>
    </tr>
  </table>
  <table>
    <tr class="empty"><td colspan="5">没有找到数据。</td></tr>
  </table>
</body>
</html>`
	snapshot, err := ParseHome([]byte(html))
	if err != nil {
		t.Fatalf("ParseHome() error = %v", err)
	}
	if len(snapshot.Devices) != 0 {
		t.Fatalf("expected 0 devices, got %d", len(snapshot.Devices))
	}
	if snapshot.Package.UsedTrafficBytes != 512500000 {
		t.Fatalf("UsedTrafficBytes = %d, want 512500000", snapshot.Package.UsedTrafficBytes)
	}
	if snapshot.Package.UsedDurationSeconds != 9000 {
		t.Fatalf("UsedDurationSeconds = %d, want 9000", snapshot.Package.UsedDurationSeconds)
	}
	if snapshot.Package.PackageCostMinor != 3000 || snapshot.Package.BalanceMinor != -1234 || !snapshot.Package.Overdue {
		t.Fatalf("Package = %#v", snapshot.Package)
	}
}

func TestParseHomeNegativeCases(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		wantErr error
	}{
		{name: "empty", body: "", wantErr: ErrUnrecognized},
		{name: "cas login redirect page", body: `<html><form id="loginForm" action="/tpass/login"></form></html>`, wantErr: ErrAuthRequired},
		{name: "dashboard login page", body: `<html><form action="/site/login"><input type="password"></form></html>`, wantErr: ErrAuthRequired},
		{name: "missing csrf", body: strings.Replace(syntheticHomeHTML, `name="csrf-token"`, `name="other"`, 1), wantErr: ErrUnrecognized},
		{name: "missing username", body: strings.Replace(syntheticHomeHTML, `<li><label>用户名</label>20250001</li>`, ``, 1), wantErr: ErrUnrecognized},
		{name: "missing package row", body: strings.Replace(syntheticHomeHTML, `data-col-seq="6"`, `data-col-seq="60"`, 1), wantErr: ErrUnrecognized},
		{name: "invalid device ip", body: strings.Replace(syntheticHomeHTML, `10.0.0.10`, `not-an-ip`, 1), wantErr: ErrUnrecognized},
		{name: "invalid device sid", body: strings.Replace(syntheticHomeHTML, `data-key="987654"`, `data-key="abc/../1"`, 1), wantErr: ErrUnrecognized},
		{name: "duplicate device sid", body: strings.Replace(syntheticHomeHTML, `data-key="987655"`, `data-key="987654"`, 1), wantErr: ErrUnrecognized},
		{name: "invalid device time", body: strings.Replace(syntheticHomeHTML, `2026-08-27 12:30:45`, `invalid-date`, 1), wantErr: ErrUnrecognized},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseHome([]byte(tc.body)); !errors.Is(err, tc.wantErr) {
				t.Fatalf("ParseHome() err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestTrafficAndDurationParsers(t *testing.T) {
	trafficCases := map[string]int64{
		"0":      0,
		"0B":     0,
		"100 b":  100,
		"2.5 K":  2500,
		"1 KiB":  1024,
		"1.5M":   1500000,
		"1 MiB":  1048576,
		"2.25GB": 2250000000,
		"1 GiB":  1073741824,
		"1.5 TB": 1500000000000,
	}
	for input, want := range trafficCases {
		got, err := parseTrafficBytes(input)
		if err != nil || got != want {
			t.Fatalf("parseTrafficBytes(%q) = (%d, %v), want %d", input, got, err, want)
		}
	}
	for _, bad := range []string{"", "-1G", "12XB", "abc"} {
		if _, err := parseTrafficBytes(bad); err == nil {
			t.Fatalf("parseTrafficBytes(%q) succeeded unexpectedly", bad)
		}
	}

	durationCases := map[string]int64{
		"0":         0,
		"3600":      3600,
		"12:34":     12*60 + 34,
		"100:05:09": 100*3600 + 5*60 + 9,
		"1天2小时3分4秒": 86400 + 7200 + 180 + 4,
		"45分钟":      2700,
		"90秒":       90,
		"2h30m15s":  9015,
	}
	for input, want := range durationCases {
		got, err := parseDurationSeconds(input)
		if err != nil || got != want {
			t.Fatalf("parseDurationSeconds(%q) = (%d, %v), want %d", input, got, err, want)
		}
	}
	for _, bad := range []string{"", "10:99:00", "1:2:3:4", "abc"} {
		if _, err := parseDurationSeconds(bad); err == nil {
			t.Fatalf("parseDurationSeconds(%q) succeeded unexpectedly", bad)
		}
	}
}

func TestKickHelpers(t *testing.T) {
	if !ValidSessionID("123456") || ValidSessionID("") || ValidSessionID("12a") || ValidSessionID("../1") {
		t.Fatal("ValidSessionID check failed")
	}
	encoded, err := EncodeKickForm("abc+/=123")
	if err != nil || encoded != "_csrf-8800=abc%2B%2F%3D123" {
		t.Fatalf("EncodeKickForm() = (%q, %v)", encoded, err)
	}
	if _, err := EncodeKickForm(""); !errors.Is(err, ErrUnrecognized) {
		t.Fatalf("empty CSRF should fail, got %v", err)
	}
	if err := ParseKickResponse([]byte(`<div class="alert">下线请求已发出</div>`)); err != nil {
		t.Fatalf("ParseKickResponse(success) = %v", err)
	}
	if err := ParseKickResponse([]byte(`<form id="loginForm"></form>`)); !errors.Is(err, ErrAuthRequired) {
		t.Fatalf("ParseKickResponse(login) = %v", err)
	}
	if err := ParseKickResponse([]byte(`<div>下线失败：记录不存在</div>`)); !errors.Is(err, ErrKickRejected) {
		t.Fatalf("ParseKickResponse(rejected) = %v", err)
	}
	if err := ParseKickResponse([]byte(`<html>unexpected</html>`)); !errors.Is(err, ErrUnrecognized) {
		t.Fatalf("ParseKickResponse(unknown) = %v", err)
	}
}

func TestCanonicalPackageUnit(t *testing.T) {
	for input, want := range map[string]string{"12.34G": "GB", "512m": "MB", "1024K": "KB", "1t": "TB", "1BYTE": "B", "1bytes": "B", "1GiB": "GiB", "1": "B"} {
		data, err := ParseHome([]byte(strings.Replace(syntheticHomeHTML, "12.34G", input, 1)))
		if err != nil || data.Package.TrafficUnit != want {
			t.Errorf("%v => %s, %v", input, data.Package.TrafficUnit, err)
		}
	}
	if _, ok := TrafficUnit("X"); ok {
		t.Fatal("unknown unit accepted")
	}
}
