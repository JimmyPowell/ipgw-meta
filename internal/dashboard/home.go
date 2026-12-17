package dashboard

import (
	"bytes"
	"math"
	"math/big"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

var (
	shanghaiZone      = time.FixedZone("Asia/Shanghai", 8*3600)
	usernamePattern   = regexp.MustCompile(`^[A-Za-z0-9._@-]{1,128}$`)
	sessionIDPattern  = regexp.MustCompile(`^[0-9]{1,32}$`)
	unsignedIntRE     = regexp.MustCompile(`^[0-9]+$`)
	decimalMoneyRE    = regexp.MustCompile(`^-?[0-9]+(?:\.[0-9]+)?$`)
	trafficValueRE    = regexp.MustCompile(`(?i)^([0-9]+(?:\.[0-9]+)?)\s*(|b|bytes?|k|kb|kib|m|mb|mib|g|gb|gib|t|tb|tib)$`)
	chineseDurationRE = regexp.MustCompile(`^(?:([0-9]+)\s*天)?\s*(?:([0-9]+)\s*(?:小时|时))?\s*(?:([0-9]+)\s*(?:分钟|分))?\s*(?:([0-9]+)\s*秒)?$`)
	englishDurationRE = regexp.MustCompile(`(?i)^(?:([0-9]+)\s*d)?\s*(?:([0-9]+)\s*h)?\s*(?:([0-9]+)\s*m)?\s*(?:([0-9]+)\s*s)?$`)
)

// ParseHome parses the authenticated :8800/home HTML document into a validated
// HomeSnapshot. Missing or structurally unexpected data fails closed.
func ParseHome(data []byte) (HomeSnapshot, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return HomeSnapshot{}, ErrUnrecognized
	}

	document, err := goquery.NewDocumentFromReader(bytes.NewReader(trimmed))
	if err != nil {
		return HomeSnapshot{}, ErrUnrecognized
	}

	if looksLikeLoginPage(document, trimmed) {
		return HomeSnapshot{}, ErrAuthRequired
	}

	csrfToken, ok := extractCSRFToken(document)
	if !ok {
		return HomeSnapshot{}, ErrUnrecognized
	}

	basic, err := extractBasicInfo(document)
	if err != nil {
		return HomeSnapshot{}, err
	}

	pkg, err := extractPackageInfo(document)
	if err != nil {
		return HomeSnapshot{}, err
	}

	devices, err := extractOnlineDevices(document)
	if err != nil {
		return HomeSnapshot{}, err
	}

	return HomeSnapshot{
		CSRFToken: csrfToken,
		Basic:     basic,
		Package:   pkg,
		Devices:   devices,
	}, nil
}

func looksLikeLoginPage(document *goquery.Document, raw []byte) bool {
	if document.Find("form#loginForm").Length() > 0 {
		return true
	}
	loginAction := false
	document.Find("form[action]").Each(func(_ int, form *goquery.Selection) {
		action, _ := form.Attr("action")
		lower := strings.ToLower(action)
		if strings.Contains(lower, "/site/login") || strings.Contains(lower, "/tpass/login") {
			loginAction = true
		}
	})
	if loginAction {
		return true
	}
	title := strings.TrimSpace(document.Find("title").First().Text())
	if strings.Contains(title, "统一身份认证") || strings.Contains(title, "登录") {
		if document.Find(`meta[name="csrf-token"]`).Length() == 0 || document.Find(`input[type="password"]`).Length() > 0 {
			return true
		}
	}
	_ = raw
	return false
}

func extractCSRFToken(document *goquery.Document) (string, bool) {
	meta := document.Find(`meta[name="csrf-token"]`)
	if meta.Length() == 0 {
		return "", false
	}
	token, exists := meta.First().Attr("content")
	if !exists {
		return "", false
	}
	token = strings.TrimSpace(token)
	if token == "" || len(token) > 512 || strings.ContainsAny(token, "\r\n\t ") {
		return "", false
	}
	return token, true
}

func extractBasicInfo(document *goquery.Document) (BasicInfo, error) {
	var username, name string
	var usernameFound, nameFound bool

	document.Find("li").Each(func(_ int, item *goquery.Selection) {
		label := item.Find("label").First()
		if label.Length() == 0 {
			return
		}
		labelText := normalizeLabel(label.Text())
		value := extractTextExcludingLabels(item.Get(0))
		value = strings.TrimSpace(strings.TrimLeft(value, ":："))
		switch labelText {
		case "用户名":
			if !usernameFound {
				username = value
				usernameFound = true
			}
		case "姓名":
			if !nameFound {
				name = value
				nameFound = true
			}
		}
	})

	if !usernameFound || !nameFound || !usernamePattern.MatchString(username) {
		return BasicInfo{}, ErrUnrecognized
	}
	return BasicInfo{Username: username, Name: name}, nil
}

func normalizeLabel(text string) string {
	trimmed := strings.TrimSpace(text)
	return strings.TrimRight(trimmed, ":： ")
}

func extractTextExcludingLabels(node *html.Node) string {
	if node == nil {
		return ""
	}
	var builder strings.Builder
	var walk func(*html.Node)
	walk = func(current *html.Node) {
		if current.Type == html.ElementNode && strings.EqualFold(current.Data, "label") {
			return
		}
		if current.Type == html.TextNode {
			builder.WriteString(current.Data)
		}
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		walk(child)
	}
	return builder.String()
}

func extractPackageInfo(document *goquery.Document) (PackageInfo, error) {
	var matched []*goquery.Selection
	document.Find("tr").Each(func(_ int, row *goquery.Selection) {
		if _, hasKey := row.Attr("data-key"); hasKey {
			// Online device rows use data-key="<sid>" and have data-col-seq="0","1","3","7","9".
			// Package rows either omit data-key or carry cols 3,4,6,7 without col 9.
			if row.Find(`td[data-col-seq="9"]`).Length() > 0 {
				return
			}
		}
		if row.Find(`td[data-col-seq="3"]`).Length() == 1 &&
			row.Find(`td[data-col-seq="4"]`).Length() == 1 &&
			row.Find(`td[data-col-seq="6"]`).Length() == 1 &&
			row.Find(`td[data-col-seq="7"]`).Length() == 1 {
			matched = append(matched, row)
		}
	})
	if len(matched) < 1 {
		return PackageInfo{}, ErrUnrecognized
	}

	row := matched[0]
	trafficText := strings.TrimSpace(row.Find(`td[data-col-seq="3"]`).First().Text())
	durationText := strings.TrimSpace(row.Find(`td[data-col-seq="4"]`).First().Text())
	costText := strings.TrimSpace(row.Find(`td[data-col-seq="6"]`).First().Text())
	balanceText := strings.TrimSpace(row.Find(`td[data-col-seq="7"]`).First().Text())

	trafficBytes, err := parseTrafficBytes(trafficText)
	if err != nil {
		return PackageInfo{}, ErrUnrecognized
	}
	durationSeconds, err := parseDurationSeconds(durationText)
	if err != nil {
		return PackageInfo{}, ErrUnrecognized
	}
	costMinor, err := parseMoneyMinor(costText)
	if err != nil {
		return PackageInfo{}, ErrUnrecognized
	}
	balanceMinor, err := parseMoneyMinor(balanceText)
	if err != nil {
		return PackageInfo{}, ErrUnrecognized
	}

	parts := trafficValueRE.FindStringSubmatch(strings.ReplaceAll(strings.TrimSpace(trafficText), ",", ""))
	if len(parts) != 3 {
		return PackageInfo{}, ErrUnrecognized
	}
	_, fraction, _ := strings.Cut(parts[1], ".")
	unit, ok := TrafficUnit(parts[2])
	if !ok {
		return PackageInfo{}, ErrUnrecognized
	}
	return PackageInfo{
		TrafficUnit: unit, TrafficDecimals: len(fraction),
		UsedTrafficBytes:    trafficBytes,
		UsedDurationSeconds: durationSeconds,
		PackageCostMinor:    costMinor,
		BalanceMinor:        balanceMinor,
		Overdue:             balanceMinor < 0,
	}, nil
}

func extractOnlineDevices(document *goquery.Document) ([]OnlineDevice, error) {
	devices := make([]OnlineDevice, 0)
	seen := make(map[string]struct{})
	var parseErr error

	document.Find("tr[data-key]").EachWithBreak(func(_ int, row *goquery.Selection) bool {
		// Online device rows carry col 1 (IP), col 3 (start time), col 7 (stage),
		// and col 9 (kick action), whereas package table rows also have data-key
		// and col 0/1/3/7 but carry col 4 & col 6 instead of col 9.
		if row.Find(`td[data-col-seq="9"]`).Length() != 1 ||
			row.Find(`td[data-col-seq="4"]`).Length() > 0 ||
			row.Find(`td[data-col-seq="6"]`).Length() > 0 {
			return true
		}
		if row.Find(`td[data-col-seq="1"]`).Length() != 1 ||
			row.Find(`td[data-col-seq="3"]`).Length() != 1 ||
			row.Find(`td[data-col-seq="7"]`).Length() != 1 {
			return true
		}

		sid, _ := row.Attr("data-key")
		sid = strings.TrimSpace(sid)
		if !ValidSessionID(sid) {
			parseErr = ErrUnrecognized
			return false
		}
		if _, duplicate := seen[sid]; duplicate {
			parseErr = ErrUnrecognized
			return false
		}
		seen[sid] = struct{}{}

		ipText := strings.TrimSpace(row.Find(`td[data-col-seq="1"]`).First().Text())
		ip, err := netip.ParseAddr(ipText)
		if err != nil || !ip.IsValid() || ip.IsUnspecified() {
			parseErr = ErrUnrecognized
			return false
		}

		startText := strings.TrimSpace(row.Find(`td[data-col-seq="3"]`).First().Text())
		startedAt, err := parseDashboardTime(startText)
		if err != nil {
			parseErr = ErrUnrecognized
			return false
		}

		location := strings.TrimSpace(row.Find(`td[data-col-seq="7"]`).First().Text())
		devices = append(devices, OnlineDevice{
			ID:        sid,
			IP:        ip,
			StartedAt: startedAt,
			Location:  location,
		})
		return true
	})

	if parseErr != nil {
		return nil, parseErr
	}
	return devices, nil
}

// TrafficUnit returns the canonical display label without scaling a byte count.
func TrafficUnit(raw string) (string, bool) {
	switch u := strings.ToLower(raw); u {
	case "", "b", "byte", "bytes":
		return "B", true
	case "k", "kb", "m", "mb", "g", "gb", "t", "tb":
		return strings.ToUpper(u[:1]) + "B", true
	case "kib", "mib", "gib", "tib":
		return strings.ToUpper(u[:1]) + "iB", true
	}
	return "", false
}

// parseTrafficBytes parses human-formatted traffic quantities (e.g. "12.34G",
// "512 MB", "1024K", "0B", "1.5 GiB") into integer bytes without float drift.
func parseTrafficBytes(raw string) (int64, error) {
	trimmed := strings.ReplaceAll(strings.TrimSpace(raw), ",", "")
	matches := trafficValueRE.FindStringSubmatch(trimmed)
	if len(matches) != 3 {
		return 0, ErrUnrecognized
	}
	value, ok := new(big.Rat).SetString(matches[1])
	if !ok || value.Sign() < 0 {
		return 0, ErrUnrecognized
	}
	var multiplier int64
	unit, _ := TrafficUnit(matches[2])
	switch unit {
	case "B":
		multiplier = 1
	case "KB":
		multiplier = 1000
	case "KiB":
		multiplier = 1024
	case "MB":
		multiplier = 1000 * 1000
	case "MiB":
		multiplier = 1024 * 1024
	case "GB":
		multiplier = 1000 * 1000 * 1000
	case "GiB":
		multiplier = 1024 * 1024 * 1024
	case "TB":
		multiplier = 1000 * 1000 * 1000 * 1000
	case "TiB":
		multiplier = 1024 * 1024 * 1024 * 1024
	default:
		return 0, ErrUnrecognized
	}

	scaled := new(big.Rat).Mul(value, big.NewRat(multiplier, 1))
	num := new(big.Int).Set(scaled.Num())
	den := scaled.Denom()
	// Half-up rounding: (num*2 + den) / (2*den)
	two := big.NewInt(2)
	rounded := new(big.Int).Mul(num, two)
	rounded.Add(rounded, den)
	rounded.Quo(rounded, new(big.Int).Mul(den, two))
	if !rounded.IsInt64() || rounded.Sign() < 0 {
		return 0, ErrUnrecognized
	}
	return rounded.Int64(), nil
}

// parseDurationSeconds parses Srun duration formats into integer seconds:
// plain seconds ("3600"), colon notation ("12:34:56", "34:56"), Chinese units
// ("1天2小时3分4秒", "45分钟", "120秒"), and English units ("1d2h3m4s").
func parseDurationSeconds(raw string) (int64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, ErrUnrecognized
	}
	if unsignedIntRE.MatchString(trimmed) {
		seconds, err := strconv.ParseInt(trimmed, 10, 64)
		if err != nil || seconds < 0 {
			return 0, ErrUnrecognized
		}
		return seconds, nil
	}
	if strings.Contains(trimmed, ":") {
		parts := strings.Split(trimmed, ":")
		if len(parts) != 2 && len(parts) != 3 {
			return 0, ErrUnrecognized
		}
		values := make([]int64, len(parts))
		for i, part := range parts {
			part = strings.TrimSpace(part)
			if !unsignedIntRE.MatchString(part) {
				return 0, ErrUnrecognized
			}
			v, err := strconv.ParseInt(part, 10, 64)
			if err != nil || v < 0 {
				return 0, ErrUnrecognized
			}
			values[i] = v
		}
		if len(values) == 2 {
			if values[1] >= 60 {
				return 0, ErrUnrecognized
			}
			return combineDuration(0, 0, values[0], values[1])
		}
		if values[1] >= 60 || values[2] >= 60 {
			return 0, ErrUnrecognized
		}
		return combineDuration(0, values[0], values[1], values[2])
	}
	if matches := chineseDurationRE.FindStringSubmatch(trimmed); len(matches) == 5 &&
		(matches[1] != "" || matches[2] != "" || matches[3] != "" || matches[4] != "") {
		return parseDurationGroups(matches[1:])
	}
	if matches := englishDurationRE.FindStringSubmatch(trimmed); len(matches) == 5 &&
		(matches[1] != "" || matches[2] != "" || matches[3] != "" || matches[4] != "") {
		return parseDurationGroups(matches[1:])
	}
	return 0, ErrUnrecognized
}

func parseDurationGroups(groups []string) (int64, error) {
	var parsed [4]int64
	for i, group := range groups {
		if group == "" {
			continue
		}
		v, err := strconv.ParseInt(group, 10, 64)
		if err != nil || v < 0 {
			return 0, ErrUnrecognized
		}
		parsed[i] = v
	}
	return combineDuration(parsed[0], parsed[1], parsed[2], parsed[3])
}

func combineDuration(days, hours, minutes, seconds int64) (int64, error) {
	total := new(big.Int)
	addScaled := func(value, factor int64) {
		term := new(big.Int).Mul(big.NewInt(value), big.NewInt(factor))
		total.Add(total, term)
	}
	addScaled(days, 86400)
	addScaled(hours, 3600)
	addScaled(minutes, 60)
	addScaled(seconds, 1)
	if !total.IsInt64() || total.Sign() < 0 || total.Int64() > math.MaxInt64 {
		return 0, ErrUnrecognized
	}
	return total.Int64(), nil
}

// parseMoneyMinor parses a decimal currency amount into minor units (CNY cents)
// without using floating point arithmetic.
func parseMoneyMinor(raw string) (int64, error) {
	trimmed := strings.TrimSpace(raw)
	trimmed = strings.TrimPrefix(trimmed, "￥")
	trimmed = strings.TrimPrefix(trimmed, "¥")
	trimmed = strings.TrimPrefix(trimmed, "CNY")
	trimmed = strings.TrimSuffix(trimmed, "元")
	trimmed = strings.TrimSuffix(trimmed, "CNY")
	trimmed = strings.TrimSuffix(trimmed, "R")
	trimmed = strings.TrimSpace(trimmed)
	if !decimalMoneyRE.MatchString(trimmed) {
		return 0, ErrUnrecognized
	}
	negative := strings.HasPrefix(trimmed, "-")
	unsigned := strings.TrimPrefix(trimmed, "-")
	parts := strings.SplitN(unsigned, ".", 2)
	whole := parts[0]
	fraction := ""
	if len(parts) == 2 {
		fraction = parts[1]
	}
	if len(fraction) > 2 {
		for _, digit := range fraction[2:] {
			if digit != '0' {
				return 0, ErrUnrecognized
			}
		}
		fraction = fraction[:2]
	}
	for len(fraction) < 2 {
		fraction += "0"
	}
	minorDigits := strings.TrimLeft(whole+fraction, "0")
	if minorDigits == "" {
		minorDigits = "0"
	}
	if negative && minorDigits != "0" {
		minorDigits = "-" + minorDigits
	}
	minor, err := strconv.ParseInt(minorDigits, 10, 64)
	if err != nil {
		return 0, ErrUnrecognized
	}
	return minor, nil
}

func parseDashboardTime(raw string) (time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Time{}, ErrUnrecognized
	}
	if ts, err := time.Parse(time.RFC3339, trimmed); err == nil {
		return ts.UTC(), nil
	}
	for _, layout := range []string{
		"2006-01-02 15:04:05",
		"2006/01/02 15:04:05",
		"2006-01-02 15:04",
	} {
		if ts, err := time.ParseInLocation(layout, trimmed, shanghaiZone); err == nil {
			return ts.UTC(), nil
		}
	}
	return time.Time{}, ErrUnrecognized
}
