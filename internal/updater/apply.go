package updater

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func runOfflineInstaller(ctx context.Context, goos, scriptPath, archivePath, bundleSHA256, targetVersion string, layout installerLayout) error {
	env := append(os.Environ(), "IPGW_MANAGED_ACTIVE="+layout.activeVersion)
	var cmd *exec.Cmd
	if goos == "windows" {
		args := []string{
			"-NoProfile", "-ExecutionPolicy", "Bypass",
			"-File", scriptPath,
			"-BundlePath", archivePath,
			"-BundleSha256", bundleSHA256,
			"-Version", targetVersion,
			"-InstallRoot", layout.installRoot,
			"-BinDir", layout.binDir,
		}
		cmd = exec.CommandContext(ctx, "powershell.exe", args...)
	} else {
		args := []string{
			scriptPath,
			"--bundle", archivePath,
			"--bundle-sha256", bundleSHA256,
			"--version", targetVersion,
			"--install-root", layout.installRoot,
			"--bin-dir", layout.binDir,
		}
		cmd = exec.CommandContext(ctx, "bash", args...)
		env = append(env, "IPGW_MANAGED_UPDATE=1")
	}
	cmd.Env = env
	output, err := cmd.CombinedOutput()
	if err != nil {
		err = fmt.Errorf("offline installer failed: %w (%s)", err, strings.TrimSpace(string(output)))
		if cmd.Process != nil {
			// The exit status does not tell a complete rollback from a partial one,
			// nor from a committed update whose cleanup failed.
			err = errors.Join(err, ErrStateUnconfirmed)
		}
		return err
	}
	return nil
}

type plannedEntry struct {
	name     string
	target   string
	staged   string
	backup   string
	hadOld   bool
	swapped  bool
	backedUp bool
}

// restoreEntries undoes replaced entries in reverse order. It reports whether
// every entry is back in its previous state.
func restoreEntries(plans []plannedEntry) bool {
	complete := true
	for i := len(plans) - 1; i >= 0; i-- {
		p := &plans[i]
		var err error
		if p.swapped {
			err = os.Remove(p.target)
		}
		if p.backedUp {
			err = os.Rename(p.backup, p.target)
		}
		complete = complete && err == nil
	}
	return complete
}

// applyStandaloneDirectory atomically replaces all three sibling binaries in
// targetDir (ipgw, ipgw-meta, ipgw-legacy) with backup + reverse rollback on
// any error. On Windows, renaming a running .exe to .old.<nonce> succeeds so
// the new binary can take its place immediately.
func applyStandaloneDirectory(targetDir, stageDir, goos string, failAfterEntry int, recheck func() error) (int, error) {
	info, err := os.Lstat(targetDir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return 0, errors.New("refusing to update symlink or non-directory target")
	}

	lock := filepath.Join(targetDir, layoutLock)
	if err := os.Mkdir(lock, 0o700); err != nil {
		return 0, fmt.Errorf("acquire CLI binary directory lock: %w", err)
	}
	defer os.Remove(lock)
	if err := recheck(); err != nil {
		return 0, err
	}

	cleanupStaleBackups(targetDir)

	nonceBytes := make([]byte, 6)
	if _, err := rand.Read(nonceBytes); err != nil {
		return 0, err
	}
	nonce := hex.EncodeToString(nonceBytes)

	names := expectedBinaryNames(goos)
	plans := make([]plannedEntry, 0, len(names))
	for _, name := range names {
		target := filepath.Join(targetDir, name)
		hadOld := false
		if st, err := os.Lstat(target); err == nil {
			if !st.Mode().IsRegular() {
				return 0, fmt.Errorf("refusing to replace non-regular CLI entry %s", name)
			}
			hadOld = true
		} else if !errors.Is(err, os.ErrNotExist) {
			return 0, err
		}
		staged := filepath.Join(targetDir, "."+name+".new."+nonce)
		backup := filepath.Join(targetDir, "."+name+".old."+nonce)
		plans = append(plans, plannedEntry{
			name:   name,
			target: target,
			staged: staged,
			backup: backup,
			hadOld: hadOld,
		})
	}

	// Phase 1: copy verified binaries into same-directory staging files (same volume).
	cleanupStaged := func() {
		for _, p := range plans {
			_ = os.Remove(p.staged)
		}
	}
	mode := os.FileMode(0o755)
	for _, p := range plans {
		if err := copyFileMode(filepath.Join(stageDir, p.name), p.staged, mode); err != nil {
			cleanupStaged()
			return 0, fmtSafeErr("stage binary", err)
		}
	}

	rollback := func(cause error) error {
		if !restoreEntries(plans) {
			cause = errors.Join(cause, ErrStateUnconfirmed)
		}
		cleanupStaged()
		return cause
	}

	// Phase 2: move existing binaries to backups, then move staged binaries into place.
	for i := range plans {
		p := &plans[i]
		if failAfterEntry > 0 && i == failAfterEntry {
			return 0, rollback(errors.New("injected update failure"))
		}
		if p.hadOld {
			if err := os.Rename(p.target, p.backup); err != nil {
				return 0, rollback(fmtSafeErr("backup existing binary", err))
			}
			p.backedUp = true
		}
		if err := os.Rename(p.staged, p.target); err != nil {
			return 0, rollback(fmtSafeErr("activate new binary", err))
		}
		p.swapped = true
	}

	// Phase 3: best-effort cleanup of .old backups (on Windows the currently
	// running .exe backup may remain locked until process exit and will be
	// removed on the next update run).
	for _, p := range plans {
		if p.backedUp {
			_ = os.Remove(p.backup)
		}
	}
	return len(plans), nil
}

func cleanupStaleBackups(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".ipgw") && strings.Contains(name, ".old.") {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
}
