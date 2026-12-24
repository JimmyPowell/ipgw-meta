package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	ipgw "github.com/UnbalancedCat/ipgw-meta"
	"github.com/UnbalancedCat/ipgw-meta/internal/updater"
)

func (r commandRuntime) runUpdate(ctx context.Context, args []string) int {
	checkOnly := false
	yes := false
	for _, arg := range args {
		switch arg {
		case "--check":
			if checkOnly {
				return r.render.failure("update", invalidArgument(fmt.Errorf("--check was specified more than once")))
			}
			checkOnly = true
		case "-y", "--yes":
			if yes {
				return r.render.failure("update", invalidArgument(fmt.Errorf("--yes was specified more than once")))
			}
			yes = true
		default:
			return r.render.failure("update", invalidArgument(fmt.Errorf("unknown update flag")))
		}
	}

	if !checkOnly && !yes && (!r.isTTY || r.render.mode == outputJSON) {
		return r.render.failure("update", invalidArgument(fmt.Errorf("update requires --yes in non-interactive or JSON mode (or use --check)")))
	}

	client := r.updater
	if client == nil {
		var progress io.Writer
		if r.isTTY && r.render.mode == outputHuman {
			progress = r.render.err
		}
		client = updater.New(updater.Options{
			CurrentVersion:  r.version,
			Progress:        progress,
			ProgressColumns: func() int { return deviceColumns(r.render.err) },
		})
	}

	r.ttyProgress("Checking latest release...")
	check, err := client.Check(ctx)
	r.clearTTYProgress()
	if err != nil {
		return r.render.failure("update", mapUpdateError(err))
	}

	if checkOnly || !check.UpdateAvailable {
		if r.render.mode == outputHuman {
			p := r.palette()
			statusText := p.green("up_to_date")
			if check.UpdateAvailable {
				statusText = p.yellow("update_available")
			}
			rows := []kvRow{
				{Label: "Status", Value: statusText},
				{Label: "Current", Value: check.CurrentVersion},
				{Label: "Latest", Value: check.LatestVersion},
				{Label: "Platform", Value: check.Platform},
			}
			if check.UpdateAvailable && check.ReleaseURL != "" {
				rows = append(rows, kvRow{Label: "Release", Value: check.ReleaseURL})
			}
			r.printBanner()
			renderKV(r.render.out, p, rows)
		}
		return r.render.success("update", check)
	}

	if !yes {
		confirmed, err := r.confirmUpdate(check.CurrentVersion, check.LatestVersion)
		if err != nil {
			return r.render.failure("update", err)
		}
		if !confirmed {
			return r.render.failure("update", context.Canceled)
		}
	}

	applied, err := client.Apply(ctx, check)
	if err != nil {
		return r.render.failure("update", mapUpdateError(err))
	}

	if r.render.mode == outputHuman {
		p := r.palette()
		rows := []kvRow{
			{Label: "Outcome", Value: p.green(applied.Outcome)},
			{Label: "Previous", Value: applied.CurrentVersion},
			{Label: "Version", Value: p.green(applied.TargetVersion)},
			{Label: "Platform", Value: applied.Platform},
			{Label: "Layout", Value: applied.Layout},
		}
		r.printBanner()
		renderKV(r.render.out, p, rows)
		r.warnIfPathShadowed()
	}
	return r.render.success("update", applied)
}

func (r commandRuntime) warnIfPathShadowed() {
	exePath, err := os.Executable()
	if err != nil || exePath == "" {
		return
	}
	found, err := exec.LookPath("ipgw")
	if err != nil || found == "" {
		return
	}
	exeDir := filepath.Clean(filepath.Dir(exePath))
	foundDir := filepath.Clean(filepath.Dir(found))
	if !strings.EqualFold(exeDir, foundDir) {
		// Also allow official installer layout where exe is in versions/<ver> and PATH points to bin/.
		if strings.EqualFold(filepath.Base(filepath.Dir(exeDir)), "versions") {
			return
		}
		_, _ = fmt.Fprintf(r.render.err, "Note: 'ipgw' on your PATH currently resolves to %s. Remove older copies if 'ipgw -V' still shows an older version.\n", found)
	}
}

func (r commandRuntime) confirmUpdate(current, latest string) (bool, error) {
	if r.input == nil {
		return false, configFailure(fmt.Errorf("confirmation input is unavailable"))
	}
	_, _ = fmt.Fprintf(r.render.err, "Update IPGW-Meta from %s to %s? [y/N]: ", current, latest)
	reader := bufio.NewReader(r.input)
	line, err := reader.ReadString('\n')
	if err != nil && len(line) == 0 {
		return false, err
	}
	answer := strings.TrimSpace(line)
	return strings.EqualFold(answer, "y") || strings.EqualFold(answer, "yes"), nil
}

func mapUpdateError(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	switch {
	case errors.Is(err, updater.ErrInsecureURL),
		errors.Is(err, updater.ErrInvalidVersion),
		errors.Is(err, updater.ErrAssetNotFound),
		errors.Is(err, updater.ErrChecksumMismatch),
		errors.Is(err, updater.ErrManifestInvalid),
		errors.Is(err, updater.ErrArchiveUnsafe),
		errors.Is(err, updater.ErrSizeLimitExceeded):
		return &ipgw.Error{Code: ipgw.CodeProtocolChanged, Message: err.Error(), Cause: err}
	default:
		return &ipgw.Error{Code: ipgw.CodeNetwork, Message: "update failed: " + err.Error(), Retryable: true, Cause: err}
	}
}
