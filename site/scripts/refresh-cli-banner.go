//go:build ignore

// Run from the repository root after changing the CLI release or artwork:
// go run ./site/scripts/refresh-cli-banner.go
// The site builds from the checked-in output and does not need Go.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/UnbalancedCat/ipgw-meta/internal/cli"
	"github.com/UnbalancedCat/ipgw-meta/internal/config"
)

type layout struct {
	MinCols int      `json:"minCols"`
	Rows    []string `json:"rows"`
}

type banner struct {
	Heading string   `json:"heading"`
	Layouts []layout `json:"layouts"`
}

// Only the local logo command is allowed. No path resolver or network client.
func render(version, style string, cols int) string {
	if err := os.Setenv("COLUMNS", strconv.Itoa(cols)); err != nil {
		panic(err)
	}
	var buf bytes.Buffer
	if cli.Execute(context.Background(), cli.Options{
		Mode:       cli.ModeMeta,
		Args:       []string{"logo", "--style", style},
		IsTTY:      true,
		Out:        &buf,
		Version:    version,
		NewGateway: func(config.Paths) cli.Gateway { return nil },
	}) != 0 || !strings.HasSuffix(buf.String(), "\n\n") {
		panic("unexpected CLI logo output")
	}
	return buf.String()
}

func main() {
	if err := os.Unsetenv("NO_COLOR"); err != nil {
		panic(err)
	}
	if err := os.Setenv("TERM", "xterm-256color"); err != nil {
		panic(err)
	}
	source, err := os.ReadFile("web/src/demo/releases.ts")
	if err != nil {
		panic(err)
	}
	m := regexp.MustCompile(`export const cliVersion = "(v[0-9]+\.[0-9]+\.[0-9]+)"`).FindSubmatch(source)
	if m == nil {
		panic("expected a stable CLI release in web/src/demo/releases.ts")
	}
	version := string(m[1])
	styles := map[string]banner{}
	// Discover breakpoints from the renderer rather than duplicating them in JS.
	const maxCols = 160
	all := render(version, "all", maxCols)
	for _, style := range []string{"pixel", "shade", "ascii"} {
		var item banner
		var last string
		for cols := 1; cols <= maxCols; cols++ {
			output := render(version, style, cols)
			if output != last {
				item.Layouts = append(item.Layouts, layout{cols, strings.Split(strings.TrimSuffix(output, "\n\n"), "\n")})
				last = output
			}
		}
		var tail string
		item.Heading, tail, _ = strings.Cut(all, "\n")
		if !strings.HasPrefix(tail, last) || len(item.Layouts) != 3 {
			panic("review changes to the CLI logo format")
		}
		all = strings.TrimPrefix(tail, last)
		styles[style] = item
	}
	if all != "" {
		panic("unexpected extra CLI logo styles")
	}
	data, err := json.MarshalIndent(map[string]any{version: styles}, "", "  ")
	if err != nil {
		panic(err)
	}
	const dest = "site/src/components/simulator/cliBanner.generated.json"
	if err := os.WriteFile(dest, append(data, '\n'), 0644); err != nil {
		panic(err)
	}
	fmt.Println(dest, version)
}
