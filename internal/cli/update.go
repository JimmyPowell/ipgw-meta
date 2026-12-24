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
	"runtime"
	"strings"
	"unicode"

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
			CurrentVersion: r.version,
			Progress:       progress,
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
		return r.updateFailure(err)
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
	case errors.As(err, new(*updater.NotWritableError)), errors.Is(err, updater.ErrUnsafeLayout):
		return &ipgw.Error{Code: ipgw.CodeConfig, Message: err.Error(), Cause: err}
	case errors.Is(err, updater.ErrInstallFailed):
		return &ipgw.Error{Code: ipgw.CodeInternal, Message: updater.ErrInstallFailed.Error(), Cause: err}
	default:
		return &ipgw.Error{Code: ipgw.CodeNetwork, Message: "update failed: " + err.Error(), Retryable: true, Cause: err}
	}
}

// Values of error.details.update_reason.
const (
	updateNotWritable   = "not_writable"
	updateUnsafeLayout  = "unsafe_layout"
	updateInstallFailed = "install_failed"
	updateVerification  = "verification_failed"
)

// updateFailure explains failures that need different handling. Installer
// output and other causes may contain private paths and are never printed.
func (r commandRuntime) updateFailure(err error) int {
	mapped := mapUpdateError(err)
	var details wireErrorDetails
	var denied *updater.NotWritableError
	switch {
	case errors.As(err, &denied):
		details.UpdateReason, details.UpdateTarget = updateNotWritable, string(denied.Target)
	case errors.Is(err, updater.ErrUnsafeLayout):
		details.UpdateReason = updateUnsafeLayout
	case errors.Is(err, updater.ErrInstallFailed):
		details.UpdateReason = updateInstallFailed
	case ipgw.CodeOf(mapped) == ipgw.CodeProtocolChanged:
		details.UpdateReason = updateVerification
	}
	exit := r.render.failureWithDetails("update", mapped, details)
	if r.render.mode == outputHuman {
		for _, line := range updateAdvice(details.UpdateReason, denied) {
			_, _ = fmt.Fprintln(r.render.err, line)
		}
	}
	return exit
}

func updateAdvice(reason string, denied *updater.NotWritableError) []string {
	const manual = "https://github.com/UnbalancedCat/ipgw-meta/blob/main/docs/operations/offline-install.md"
	switch reason {
	case updateNotWritable:
		place := map[updater.UpdateTarget]string{
			updater.TargetInstallRoot: "安装目录",
			updater.TargetBinDir:      "命令入口目录",
		}[denied.Target]
		if place == "" {
			place = "程序所在目录"
		}
		lines := []string{"当前用户无法写入" + place + " " + shellQuote(denied.Dir) + "，更新需要该目录的写入权限。已安装的版本未改动。"}
		switch {
		case denied.SystemOwned:
			lines = append(lines, "这是系统级安装。请由管理员执行以下命令，保留原安装路径：", "  sudo "+shellQuote(denied.Command)+" update")
		case runtime.GOOS == "windows":
			lines = append(lines, "请核对该目录的权限。若由管理员安装，请在管理员 PowerShell 中重新运行更新。")
		default:
			lines = append(lines, "请核对该目录的属主和权限，或由安装时使用的用户执行更新。")
		}
		return lines
	case updateUnsafeLayout:
		return []string{"无法确认当前安装的目录归属，更新未执行。请使用原来的目录参数运行官方安装器。", "参考 " + manual}
	case updateInstallFailed:
		return []string{"更新在本机安装阶段失败，与网络无关。请检查磁盘空间和安装目录，或用官方安装器离线安装查看具体原因。", "参考 " + manual}
	case updateVerification:
		return []string{"发布文件不完整或未通过校验，更新未执行。请稍后重试，反复出现时到项目 Issues 反馈。"}
	}
	return nil
}

// shellQuote keeps ordinary paths readable. Other paths can be pasted into a
// POSIX shell, and control characters cannot affect the terminal.
func shellQuote(path string) string {
	plain := strings.IndexFunc(path, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(`/\:._-+@`, r)
	}) < 0
	if plain && (runtime.GOOS == "windows" || !strings.Contains(path, `\`)) {
		return path
	}
	path = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return unicode.ReplacementChar
		}
		return r
	}, path)
	if runtime.GOOS == "windows" {
		return `"` + path + `"`
	}
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}
