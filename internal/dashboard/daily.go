package dashboard

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/UnbalancedCat/ipgw-meta/internal/wirejson"
)

// DailySample contains an exact byte count for a reported calendar day.
type DailySample struct {
	Date         string
	TrafficBytes int64
}

// The daily page encodes decimal kB. Its sum times 1000 matches the
// corresponding monthly series in bytes. Reject sub-byte precision instead
// of silently rounding a changed upstream unit. Input is a JSON scalar.
func dailyBytes(raw json.RawMessage) (int64, error) {
	if len(raw) == 0 || raw[0] < '0' || raw[0] > '9' {
		return 0, ErrUnrecognized
	}
	whole, frac, _ := strings.Cut(string(raw), ".")
	frac = strings.TrimRight(frac, "0")
	if len(frac) > 3 || strings.ContainsAny(string(raw), "eE") {
		return 0, ErrUnrecognized
	}
	n, err := strconv.ParseInt(whole+frac+strings.Repeat("0", 3-len(frac)), 10, 64)
	if err != nil {
		return 0, ErrUnrecognized
	}
	return n, nil
}

var dailyAssignment = regexp.MustCompile(`(?m)^[\t ]*var[\t ]+data[\t ]*=[\t ]*([^\r\n;]+);[\t ]*\r?$`)

// ParseDailySeries reads a literal JSON data declaration. No page scripts run.
func ParseDailySeries(data []byte) ([]DailySample, error) {
	doc, err := parseLogDocument(data, "按天流量统计")
	if err != nil {
		return nil, err
	}
	var raw string
	for _, elem := range doc.Find("script:not([src])").EachIter() {
		for _, m := range dailyAssignment.FindAllStringSubmatch(elem.Text(), 2) {
			if raw != "" || m[1][0] != '{' {
				return nil, ErrUnrecognized
			}
			raw = m[1]
		}
	}
	obj, err := wirejson.DecodeObjectOrJSONP([]byte(raw))
	if err != nil || len(obj.Names()) != 2 {
		return nil, ErrUnrecognized
	}
	dates, _ := obj.Raw("category")
	series, _ := obj.Raw("series")
	var days []string
	var values []json.RawMessage
	if json.Unmarshal(dates, &days) != nil || json.Unmarshal(series, &values) != nil ||
		days == nil || values == nil || len(days) != len(values) {
		return nil, ErrUnrecognized
	}
	seen := make(map[string]bool)
	result := make([]DailySample, 0, len(days))
	for i, day := range days {
		n, valueErr := dailyBytes(values[i])
		_, dateErr := time.Parse("2006-01-02", day)

		if dateErr != nil || seen[day] || day[:4] == "0000" || valueErr != nil {
			return nil, ErrUnrecognized
		}
		seen[day] = true
		result = append(result, DailySample{Date: day, TrafficBytes: n})
	}
	return result, nil
}
