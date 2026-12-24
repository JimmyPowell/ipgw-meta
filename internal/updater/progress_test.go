package updater

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const progressLabel = "ipgw-meta-linux-amd64.tar.gz"

// testScreen interprets the few control sequences used by the progress output
// and wraps long rows like a terminal, so tests see what the user would see.
type testScreen struct {
	t        *testing.T
	columns  int
	rows     []string
	row, col int
}

func (s *testScreen) Write(b []byte) (int, error) {
	for i := 0; i < len(b); i++ {
		for len(s.rows) <= s.row {
			s.rows = append(s.rows, "")
		}
		switch c := b[i]; {
		case c == '\r':
			s.col = 0
		case c == '\n':
			s.row, s.col = s.row+1, 0
		case bytes.HasPrefix(b[i:], []byte("\x1b[J")):
			s.rows[s.row] = s.rows[s.row][:min(s.col, len(s.rows[s.row]))]
			s.rows = s.rows[:s.row+1]
			i += 2
		case c < ' ' || c > '~':
			s.t.Fatalf("unexpected byte %q in progress output", c)
		default:
			if s.col == s.columns {
				s.row, s.col = s.row+1, 0
				if len(s.rows) <= s.row {
					s.rows = append(s.rows, "")
				}
			}
			line := s.rows[s.row] + strings.Repeat(" ", max(0, s.col-len(s.rows[s.row])))
			s.rows[s.row] = line[:s.col] + string(c) + line[min(s.col+1, len(line)):]
			s.col++
		}
	}
	return len(b), nil
}

// resize narrows or widens the window. Terminals either rewrap existing rows
// and keep the cursor on the same text, or cut them off.
func (s *testScreen) resize(columns int, rewrap bool) {
	s.columns = columns
	var rows []string
	cursor := s.row
	for i, line := range s.rows {
		if i == s.row {
			cursor = len(rows)
		}
		for rewrap && len(line) > columns {
			rows = append(rows, line[:columns])
			line = line[columns:]
		}
		rows = append(rows, line[:min(len(line), columns)])
	}
	s.rows, s.row = rows, cursor
}

func (s *testScreen) lines() []string {
	var lines []string
	for _, line := range s.rows {
		if line = strings.TrimRight(line, " "); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func TestProgressUsesOneRow(t *testing.T) {
	const total = int64(10066330) // 9.60 MiB
	for _, tc := range []struct {
		columns int
		total   int64
		want    string
	}{
		{120, total, "  " + progressLabel + " [####################] 100% (9.60 / 9.60 MB) 3.20 MB/s"},
		{80, total, "  [####################] 100% (9.60 / 9.60 MB) 3.20 MB/s"},
		{40, total, "  [##########] 100% 3.20 MB/s"},
		{20, total, "100%"},
		{4, total, ""},
		{1, total, ""},
		{0, total, "  [####################] 100% (9.60 / 9.60 MB) 3.20 MB/s"},
		{120, -1, "  " + progressLabel + " (  9.60 MB) 3.20 MB/s"},
		{40, -1, "    9.60 MB 3.20 MB/s"},
		{20, -1, "  9.60 MB"},
	} {
		screen := &testScreen{t: t, columns: tc.columns}
		if tc.columns == 0 {
			screen.columns = fallbackProgressColumns
		}
		pw := &progressWriter{w: screen, columns: func() int { return tc.columns }, label: progressLabel, total: tc.total}
		// The speed changes from KB/s to MB/s while the download advances.
		for _, step := range []struct {
			percent int64
			elapsed time.Duration
		}{{0, 0}, {5, time.Second}, {10, 1100 * time.Millisecond}, {25, 2 * time.Second}, {75, 2500 * time.Millisecond}} {
			pw.written = total * step.percent / 100
			pw.start = time.Now().Add(-step.elapsed)
			pw.render(false, "\r")
			if lines := screen.lines(); len(lines) > 1 {
				t.Fatalf("%d columns: progress left %d rows: %q", tc.columns, len(lines), lines)
			}
		}
		pw.written = total
		pw.start = time.Now().Add(-3 * time.Second)
		pw.finish(true)
		want := []string{"[3/3]"}
		if tc.want != "" {
			want = []string{tc.want, "[3/3]"}
		}
		// The next stage starts on its own row, even in tiny windows.
		screen.columns = max(screen.columns, 10)
		_, _ = screen.Write([]byte("[3/3]\n"))
		if got := screen.lines(); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Fatalf("%d columns, total %d:\n got %q\nwant %q", tc.columns, tc.total, got, want)
		}
	}
}

func TestProgressFollowsResize(t *testing.T) {
	for _, rewrap := range []bool{true, false} {
		screen := &testScreen{t: t, columns: 120}
		_, _ = screen.Write([]byte("[2/3] Downloading\n"))
		pw := &progressWriter{
			w: screen, columns: func() int { return screen.columns }, label: progressLabel,
			total: 1000, start: time.Now().Add(-time.Second),
		}
		for i, columns := range []int{120, 80, 40, 20, 40, 120} {
			screen.resize(columns, rewrap)
			pw.written = int64(i+1) * 100
			pw.render(false, "\r")
			if lines := screen.lines(); len(lines) != 2 || lines[0] != "[2/3] Downloading" || !strings.Contains(lines[1], "0%") {
				t.Fatalf("rewrap=%v, %d columns: %q", rewrap, columns, lines)
			}
		}
	}
}

func TestInterruptedDownloadKeepsProgressReadable(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "1000")
		_, _ = w.Write(make([]byte, 400))
	}))
	defer server.Close()
	screen := &testScreen{t: t, columns: 80}
	client := New(Options{
		HTTPClient: server.Client(), AllowCustomHosts: true,
		Progress: screen, ProgressColumns: func() int { return screen.columns },
	})
	_, err := client.downloadFileAndHash(t.Context(), server.URL, filepath.Join(t.TempDir(), "bundle"), maxBundleBytes, progressLabel)
	if err == nil {
		t.Fatal("expected an interrupted download")
	}
	_, _ = screen.Write([]byte("Error: network request failed\n"))
	lines := screen.lines()
	if len(lines) != 2 || !strings.Contains(lines[0], " 40% ") || lines[1] != "Error: network request failed" {
		t.Fatalf("unexpected screen: %q", lines)
	}
}
