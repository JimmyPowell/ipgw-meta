package dashboard

import "testing"

func TestDailySeriesConvertsDecimalKilobytes(t *testing.T) {
	const title = "<title>按天流量统计</title>"
	const valid = `{"category":["2024-02-29","2024-03-01"],"series":[0,12.3450]}`
	page := func(data string) string { return title + "<script>\n var data = " + data + ";\n</script>" }
	rows, err := ParseDailySeries([]byte(page(valid)))
	if err != nil || len(rows) != 2 || rows[0].TrafficBytes != 0 || rows[1].Date != "2024-03-01" || rows[1].TrafficBytes != 12345 {
		t.Fatal("incorrect byte conversion")
	}
	empty, err := ParseDailySeries([]byte(page(`{"category":[],"series":[]}`)))
	if err != nil || len(empty) != 0 {
		t.Fatal("empty series")
	}
	for number, want := range map[string]int64{"0.001": 1, "1.10": 1100, "987654.321": 987654321, "9223372036854775.807": 9223372036854775807} {
		parsed, e := ParseDailySeries([]byte(page(`{"category":["2026-01-01"],"series":[` + number + `]}`)))
		if e != nil || len(parsed) != 1 || parsed[0].TrafficBytes != want {
			t.Errorf("conversion failed for %s", number)
		}
	}
	for i, bad := range []string{
		page(`{"category":["2024-01-01"],"series":[9223372036854775.808]}`),
		page(`{"category":["2024-01-01"],"series":[0.0001]}`),
		page(`{"category":["2023-02-29"],"series":[1]}`),
		page(`{"category":["2024-02-29","2024-02-29"],"series":[0,2]}`),
		page(`{"category":[],"series":[1]}`),
		page(`{"category":null,"series":null}`),
		page(`{"category":["2024-01-01"],"series":[-1]}`),
		page(`{"category":["2024-01-01"],"series":["1"]}`),
		page(`{"category":["2024-01-01"],"series":[1e999]}`),
		page(`{"category":[],"series":[],"series":[]}`),
		page(valid) + page(valid), page("compute()"), page(valid + ";other()"),
		"<title>其他统计</title><script>var data = " + valid + ";</script>",
		title + "<script src='chart.js'>var data = " + valid + ";</script>",
	} {
		if _, err := ParseDailySeries([]byte(bad)); err != ErrUnrecognized {
			t.Errorf("case %d accepted", i)
		}
	}
}
