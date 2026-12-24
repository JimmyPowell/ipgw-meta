package cli

import (
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/term"
)

type bannerStyle string

const (
	bannerStylePixel bannerStyle = "pixel"
	bannerStyleShade bannerStyle = "shade"
	bannerStyleASCII bannerStyle = "ascii"
)

var allBannerStyles = []bannerStyle{
	bannerStylePixel,
	bannerStyleShade,
	bannerStyleASCII,
}

func pickRandomBannerStyle() bannerStyle {
	return allBannerStyles[rand.IntN(len(allBannerStyles))]
}

type rgbColor struct {
	r, g, b uint8
}

// Style A (pixel): authentic 6-row ANSI Shadow all-caps "IPGW META" (69 cells wide).
var ipgwWordmarkPixel = [6]string{
	`██╗██████╗  ██████╗ ██╗    ██╗   ███╗   ███╗███████╗████████╗ █████╗ `,
	`██║██╔══██╗██╔════╝ ██║    ██║   ████╗ ████║██╔════╝╚══██╔══╝██╔══██╗`,
	`██║██████╔╝██║  ███╗██║ █╗ ██║   ██╔████╔██║█████╗     ██║   ███████║`,
	`██║██╔═══╝ ██║   ██║██║███╗██║   ██║╚██╔╝██║██╔══╝     ██║   ██╔══██║`,
	`██║██║     ╚██████╔╝╚███╔███╔╝   ██║ ╚═╝ ██║███████╗   ██║   ██║  ██║`,
	`╚═╝╚═╝      ╚═════╝  ╚══╝╚══╝    ╚═╝     ╚═╝╚══════╝   ╚═╝   ╚═╝  ╚═╝`,
}

// Style B (shade): 6-row scaled Pagga geometric shade-block "IPGW META" (█ -> ▓ -> ▒ + ░ reflection, 66 cells wide).
var ipgwWordmarkShade = [6]string{
	`██████ ██████ ███████ ██     ██    ███   ███ ██████ ██████   █████`,
	`  ▓▓   ▓▓  ▓▓ ▓▓      ▓▓     ▓▓    ▓▓▓▓ ▓▓▓▓ ▓▓       ▓▓    ▓▓  ▓▓`,
	`  ▓▓   ▓▓▓▓▓▓ ▓▓  ▓▓▓ ▓▓  ▓  ▓▓    ▓▓ ▓▓▓ ▓▓ ▓▓▓▓▓    ▓▓   ▓▓▓▓▓▓▓`,
	`  ▒▒   ▒▒     ▒▒   ▒▒ ▒▒ ▒▒▒ ▒▒    ▒▒  ▒  ▒▒ ▒▒       ▒▒   ▒▒   ▒▒`,
	`▒▒▒▒▒▒ ▒▒     ▒▒▒▒▒▒▒  ▒▒▒ ▒▒▒     ▒▒     ▒▒ ▒▒▒▒▒▒   ▒▒   ▒▒   ▒▒`,
	`░░░░░░ ░░     ░░░░░░░  ░░░ ░░░     ░░     ░░ ░░░░░░   ░░   ░░   ░░`,
}

// Style C (ascii): 5-row classic kerned FIGlet Slant "IPGW Meta" with full-height W (57 cells wide).
var ipgwWordmarkASCII = [5]string{
	`    ________  _______       __     __  ___     __       `,
	`   /  _/ __ \/ ____/ |     / /    /  |/  /__  / /_____ _`,
	`   / // /_/ / / __ | | /| / /    / /|_/ / _ \/ __/ __ ` + "`" + `/`,
	` _/ // ____/ /_/ / | |/ |/ /    / /  / /  __/ /_/ /_/ / `,
	`/___/_/    \____/  |__/|__/    /_/  /_/\___/\__/\__,_/  `,
}

// Rainbow gradient stops matching the IPGW-Meta logo spectrum.
var rainbowStops = []rgbColor{
	{168, 236, 48}, // lime yellow
	{250, 200, 42}, // golden yellow
	{250, 128, 40}, // warm orange
	{235, 64, 78},  // coral red
	{198, 48, 158}, // magenta
	{110, 86, 214}, // violet
	{36, 154, 218}, // sky blue
	{42, 196, 158}, // teal green
}

func terminalColumns(out io.Writer) int {
	if cols, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && cols > 0 {
		return cols
	}
	if w := deviceColumns(out); w > 0 {
		return w
	}
	return 100
}

// deviceColumns asks the terminal itself, so it follows window resizes. It
// returns 0 when out is not a terminal or does not report a width.
func deviceColumns(out io.Writer) int {
	if f, ok := out.(*os.File); ok && f != nil {
		if w, _, err := term.GetSize(int(f.Fd())); err == nil && w > 0 {
			return w
		}
	}
	return 0
}

func rainbowColorAt(pos, total int) rgbColor {
	if total <= 1 || len(rainbowStops) == 1 {
		return rainbowStops[0]
	}
	if pos < 0 {
		pos = 0
	}
	if pos >= total {
		pos = total - 1
	}
	scaled := float64(pos) * float64(len(rainbowStops)-1) / float64(total-1)
	idx := int(scaled)
	if idx >= len(rainbowStops)-1 {
		return rainbowStops[len(rainbowStops)-1]
	}
	t := scaled - float64(idx)
	a, b := rainbowStops[idx], rainbowStops[idx+1]
	return rgbColor{
		r: uint8(float64(a.r) + (float64(b.r)-float64(a.r))*t),
		g: uint8(float64(a.g) + (float64(b.g)-float64(a.g))*t),
		b: uint8(float64(a.b) + (float64(b.b)-float64(a.b))*t),
	}
}

func renderRainbowRunes(s string, totalWidth int, bold, italic bool) string {
	runes := []rune(s)
	if totalWidth <= 0 {
		totalWidth = len(runes)
	}
	prefix := "38;2"
	switch {
	case bold && italic:
		prefix = "1;3;38;2"
	case bold:
		prefix = "1;38;2"
	case italic:
		prefix = "3;38;2"
	}
	var b strings.Builder
	b.Grow(len(s) * 20)
	for i, r := range runes {
		if r == ' ' {
			b.WriteByte(' ')
			continue
		}
		c := rainbowColorAt(i, totalWidth)
		fmt.Fprintf(&b, "\x1b[%s;%d;%d;%dm%c\x1b[0m", prefix, c.r, c.g, c.b, r)
	}
	return b.String()
}

func isBoxShadowRune(r rune) bool {
	switch r {
	case '╔', '╗', '╚', '╝', '║', '═':
		return true
	default:
		return false
	}
}

func renderPixelWordmarkRow(row int) string {
	runes := []rune(ipgwWordmarkPixel[row])
	total := len(runes)
	var b strings.Builder
	b.Grow(len(runes) * 20)
	for i, r := range runes {
		if r == ' ' {
			b.WriteByte(' ')
			continue
		}
		c := rainbowColorAt(i, total)
		if isBoxShadowRune(r) {
			// Crisp bright metallic/pastel 3D edge outline so the extrusion pops on dark terminals.
			sr := uint8((int(c.r)*55 + 245*45) / 100)
			sg := uint8((int(c.g)*55 + 245*45) / 100)
			sb := uint8((int(c.b)*55 + 245*45) / 100)
			fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm%c\x1b[0m", sr, sg, sb, r)
		} else {
			fmt.Fprintf(&b, "\x1b[1;38;2;%d;%d;%dm%c\x1b[0m", c.r, c.g, c.b, r)
		}
	}
	return b.String()
}

func renderShadeWordmarkRow(row int) string {
	runes := []rune(ipgwWordmarkShade[row])
	total := len(runes)
	var b strings.Builder
	b.Grow(len(runes) * 20)
	for i, r := range runes {
		if r == ' ' {
			b.WriteByte(' ')
			continue
		}
		c := rainbowColorAt(i, total)
		if r == '░' {
			// Motion drop-shadow at 45% luminance of the same rainbow hue.
			fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm░\x1b[0m", c.r*45/100, c.g*45/100, c.b*45/100)
		} else {
			fmt.Fprintf(&b, "\x1b[1;38;2;%d;%d;%dm%c\x1b[0m", c.r, c.g, c.b, r)
		}
	}
	return b.String()
}

func wordmarkRows(style bannerStyle) int {
	switch style {
	case bannerStyleShade:
		return len(ipgwWordmarkShade)
	case bannerStyleASCII:
		return len(ipgwWordmarkASCII)
	default:
		return len(ipgwWordmarkPixel)
	}
}

func renderWordmarkRow(row int, style bannerStyle) string {
	switch style {
	case bannerStyleShade:
		return renderShadeWordmarkRow(row)
	case bannerStyleASCII:
		return renderRainbowRunes(ipgwWordmarkASCII[row], 57, true, false)
	default:
		return renderPixelWordmarkRow(row)
	}
}

func renderPixelLogoRow(row int) string {
	topRow := ipgwLogo24x22[row*2]
	botRow := ipgwLogo24x22[row*2+1]
	var b strings.Builder
	b.Grow(22 * 30)
	for col := 0; col < 22; col++ {
		top, bot := topRow[col], botRow[col]
		switch {
		case top.kind == 0 && bot.kind == 0:
			b.WriteByte(' ')
		case top.kind != 0 && bot.kind == 0:
			fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm▀\x1b[0m", top.r, top.g, top.b)
		case top.kind == 0 && bot.kind != 0:
			fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm▄\x1b[0m", bot.r, bot.g, bot.b)
		default:
			fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%d;48;2;%d;%d;%dm▀\x1b[0m", top.r, top.g, top.b, bot.r, bot.g, bot.b)
		}
	}
	return b.String()
}

func renderShadeLogoRow(row int) string {
	var b strings.Builder
	b.Grow(23 * 20)
	for _, px := range ipgwLogo13x23[row] {
		switch px.kind {
		case 0:
			b.WriteByte(' ')
		case 2:
			fmt.Fprintf(&b, "\x1b[1;38;2;%d;%d;%dm█\x1b[0m", px.r, px.g, px.b)
		default:
			lum := 0.299*float64(px.r) + 0.587*float64(px.g) + 0.114*float64(px.b)
			var ch rune
			switch {
			case lum >= 165:
				ch = '▓'
			case lum >= 95:
				ch = '▒'
			default:
				ch = '░'
			}
			fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm%c\x1b[0m", px.r, px.g, px.b, ch)
		}
	}
	return b.String()
}

func renderASCIILogoRow(row int) string {
	var b strings.Builder
	b.Grow(23 * 20)
	for _, px := range ipgwLogo13x23[row] {
		switch px.kind {
		case 0:
			b.WriteByte(' ')
		case 2:
			fmt.Fprintf(&b, "\x1b[1;38;2;%d;%d;%dm@\x1b[0m", px.r, px.g, px.b)
		default:
			lum := 0.299*float64(px.r) + 0.587*float64(px.g) + 0.114*float64(px.b)
			var ch byte
			switch {
			case lum >= 175:
				ch = '#'
			case lum >= 125:
				ch = '*'
			case lum >= 80:
				ch = '+'
			default:
				ch = ':'
			}
			fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm%c\x1b[0m", px.r, px.g, px.b, ch)
		}
	}
	return b.String()
}

func truncateVersion(version, name, subtitle string, maxWidth int) string {
	limit := maxWidth - displayWidth(name+subtitle)
	if limit <= 3 || displayWidth(version) <= limit {
		return version
	}
	const ellipsis = "..."
	remaining := limit - len(ellipsis)
	for i, r := range version {
		remaining -= displayWidth(string(r))
		if remaining < 0 {
			return version[:i] + ellipsis
		}
	}
	return version
}

func renderBanner(w io.Writer, p palette, version string, cols int) {
	renderBannerWithStyle(w, p, version, cols, bannerStylePixel)
}

func renderBannerWithStyle(w io.Writer, p palette, version string, cols int, style bannerStyle) {
	if !p.enabled {
		return
	}
	const name = "IPGW-Meta "
	const subtitle = " · NEU Campus Network CLI"
	version = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, version)

	minWordmarkCols := 70
	minSideBySideCols := 94
	switch style {
	case bannerStyleShade:
		minWordmarkCols = 68
		minSideBySideCols = 92
	case bannerStyleASCII:
		minWordmarkCols = 58
		minSideBySideCols = 82
	}

	if cols > 0 && cols < minWordmarkCols {
		_, _ = fmt.Fprintf(w, "%s\n\n", renderRainbowRunes(name+version, 0, true, true))
		return
	}

	ver := truncateVersion(version, name, subtitle, 56)
	wmRows := wordmarkRows(style)

	if cols >= minSideBySideCols {
		logoRows := 12
		wordmarkStart := 2
		subtitleRow := 9
		if style == bannerStyleShade {
			logoRows = 13
			wordmarkStart = 2
			subtitleRow = 9
		} else if style == bannerStyleASCII {
			logoRows = 13
			wordmarkStart = 3
			subtitleRow = 9
		}
		for row := 0; row < logoRows; row++ {
			var left string
			switch style {
			case bannerStyleShade:
				left = renderShadeLogoRow(row)
			case bannerStyleASCII:
				left = renderASCIILogoRow(row)
			default:
				left = renderPixelLogoRow(row)
			}
			switch {
			case row >= wordmarkStart && row < wordmarkStart+wmRows:
				_, _ = fmt.Fprintf(w, "%s  %s\n", left, renderWordmarkRow(row-wordmarkStart, style))
			case row == subtitleRow:
				_, _ = fmt.Fprintf(w, "%s  %s%s\n", left, renderRainbowRunes(name+ver, 0, true, true), p.dim(subtitle))
			default:
				_, _ = fmt.Fprintln(w, left)
			}
		}
		_, _ = fmt.Fprintln(w)
		return
	}

	// Medium terminals: styled rainbow wordmark + subtitle.
	for row := 0; row < wmRows; row++ {
		_, _ = fmt.Fprintln(w, renderWordmarkRow(row, style))
	}
	_, _ = fmt.Fprintf(w, "%s%s\n\n", renderRainbowRunes(name+ver, 0, true, true), p.dim(subtitle))
}

func (r commandRuntime) printBanner() {
	p := r.palette()
	if !p.enabled {
		return
	}
	// The interactive TTY check uses stdin and stderr, so check stdout too.
	if out, ok := r.render.out.(*os.File); ok && !term.IsTerminal(int(out.Fd())) {
		return
	}
	renderBannerWithStyle(r.render.out, p, r.version, terminalColumns(r.render.out), pickRandomBannerStyle())
}

func (r commandRuntime) runLogo(args []string) int {
	const command = "logo"
	style := ""
	styleSet := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--style" || arg == "-s":
			if styleSet {
				return r.render.failure(command, invalidArgument(fmt.Errorf("--style was specified more than once")))
			}
			if i+1 >= len(args) {
				return r.render.failure(command, invalidArgument(fmt.Errorf("--style requires pixel, shade, ascii, or all")))
			}
			i++
			style = args[i]
			styleSet = true
		case strings.HasPrefix(arg, "--style="):
			if styleSet {
				return r.render.failure(command, invalidArgument(fmt.Errorf("--style was specified more than once")))
			}
			style = strings.TrimPrefix(arg, "--style=")
			styleSet = true
		default:
			return r.render.failure(command, invalidArgument(fmt.Errorf("unknown logo argument")))
		}
	}
	if !styleSet {
		style = string(pickRandomBannerStyle())
	}
	switch style {
	case string(bannerStylePixel), string(bannerStyleShade), string(bannerStyleASCII), "all":
	default:
		return r.render.failure(command, invalidArgument(fmt.Errorf("--style must be pixel, shade, ascii, or all")))
	}

	if r.render.mode == outputHuman {
		p := r.palette()
		if !p.enabled {
			_, _ = fmt.Fprintf(r.render.out, "IPGW-Meta %s\n", r.version)
		} else {
			cols := terminalColumns(r.render.out)
			if style == "all" {
				for _, item := range []struct {
					label string
					st    bannerStyle
				}{
					{"Style A: pixel (12行高清半块 + ANSI Shadow 立体描边大字)", bannerStylePixel},
					{"Style B: shade (13行几何密度 + 渐变密度浮雕大字)", bannerStyleShade},
					{"Style C: ascii (13行纯ASCII + 经典FIGlet Slant斜体大字)", bannerStyleASCII},
				} {
					_, _ = fmt.Fprintf(r.render.out, "%s\n", p.bold(item.label))
					renderBannerWithStyle(r.render.out, p, r.version, cols, item.st)
				}
			} else {
				renderBannerWithStyle(r.render.out, p, r.version, cols, bannerStyle(style))
			}
		}
	}
	return r.render.success(command, map[string]any{
		"style":            style,
		"available_styles": []string{string(bannerStylePixel), string(bannerStyleShade), string(bannerStyleASCII)},
	})
}
