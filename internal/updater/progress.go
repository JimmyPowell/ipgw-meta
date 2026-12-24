package updater

import (
	"fmt"
	"io"
	"strings"
	"time"
)

// fallbackProgressColumns applies when the terminal does not report its width.
const fallbackProgressColumns = 80

// progressWriter redraws one terminal row. After each frame the cursor returns
// to the start of that row, so clearing downwards also removes a frame that
// the terminal wrapped when its window became narrower.
type progressWriter struct {
	w       io.Writer
	columns func() int
	label   string
	total   int64
	written int64
	start   time.Time
	lastAt  time.Time
}

func (p *progressWriter) Write(b []byte) (int, error) {
	n := len(b)
	p.written += int64(n)
	now := time.Now()
	if now.Sub(p.lastAt) >= 100*time.Millisecond {
		p.lastAt = now
		p.render(false, "\r")
	}
	return n, nil
}

// finish leaves the last frame on its own row. After a failure it keeps the
// real percentage, and the error message starts on the next row.
func (p *progressWriter) finish(ok bool) {
	p.render(ok, "\n")
}

func (p *progressWriter) render(done bool, end string) {
	columns := 0
	if p.columns != nil {
		columns = p.columns()
	}
	if columns <= 0 {
		columns = fallbackProgressColumns
	}
	speed := formatSpeed(p.written, time.Since(p.start).Seconds())
	frame := progressFrame(columns, p.label, p.written, p.total, done, speed)
	_, _ = fmt.Fprintf(p.w, "\r\x1b[J%s%s", frame, end)
}

// progressFrame returns the most detailed layout that fits the terminal. Every
// part is ASCII with a stable width, so the layout only changes on a resize.
func progressFrame(columns int, label string, written, total int64, done bool, speed string) string {
	speed = fmt.Sprintf("%-11s", speed)
	current := fmt.Sprintf("%.2f", mebibytes(written))
	var layouts []string
	if total > 0 {
		percent := int(min(float64(written)*100/float64(total), 100))
		if done {
			percent = 100
		}
		bar := func(cells int) string {
			filled := percent * cells / 100
			return "[" + strings.Repeat("#", filled) + strings.Repeat("-", cells-filled) + "]"
		}
		size := fmt.Sprintf("%.2f", mebibytes(total))
		size = fmt.Sprintf("(%*s / %s MB)", len(size), current, size)
		layouts = []string{
			fmt.Sprintf("  %s %s %3d%% %s %s", label, bar(20), percent, size, speed),
			fmt.Sprintf("  %s %3d%% %s %s", bar(20), percent, size, speed),
			fmt.Sprintf("  %s %3d%% %s", bar(10), percent, speed),
			fmt.Sprintf("%3d%%", percent),
		}
	} else {
		layouts = []string{
			fmt.Sprintf("  %s (%6s MB) %s", label, current, speed),
			fmt.Sprintf("  %6s MB %s", current, speed),
			fmt.Sprintf("%6s MB", current),
		}
	}
	for _, layout := range layouts {
		// Leave the last column empty because some terminals wrap on reaching it.
		if len(layout) < columns {
			return strings.TrimRight(layout, " ")
		}
	}
	return ""
}

func mebibytes(n int64) float64 { return float64(n) / (1024 * 1024) }

func formatSpeed(bytes int64, seconds float64) string {
	if seconds <= 0.05 {
		return ""
	}
	bps := float64(bytes) / seconds
	switch {
	case bps >= 1024*1024:
		return fmt.Sprintf("%.2f MB/s", bps/(1024*1024))
	case bps >= 1024:
		return fmt.Sprintf("%.0f KB/s", bps/1024)
	default:
		return fmt.Sprintf("%.0f B/s", bps)
	}
}
