package webui

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultReleaseDownloadBase = "https://github.com/UnbalancedCat/ipgw-meta/releases/download"
	maxSelfUpdateArchiveBytes  = 120 * 1024 * 1024 // 120 MB safety cap
	maxSelfUpdateBinaryBytes   = 120 * 1024 * 1024
)

var reUITag = regexp.MustCompile(`^ui-v\d+\.\d+\.\d+([.-][0-9A-Za-z.]+)?$`)

type SelfUpdateCapability struct {
	CanSelfUpdate  bool   `json:"can_self_update"`
	UpdateMethod   string `json:"update_method"`
	DisabledReason string `json:"self_update_disabled_reason,omitempty"`
	InstallDir     string `json:"install_dir,omitempty"`
}

var (
	detectDockerFn      = isRunningInDocker
	resolveExecutableFn = func() (string, error) {
		exe, err := os.Executable()
		if err != nil {
			return "", err
		}
		return filepath.EvalSymlinks(exe)
	}
	detectLinuxPkgOwnerFn = func(exe string) string {
		if exec.Command("dpkg-query", "-S", exe).Run() == nil {
			return "deb"
		}
		if exec.Command("rpm", "-qf", exe).Run() == nil {
			return "rpm"
		}
		return ""
	}
	installDirWritableFn = probeDirectoryWritable
	selfUpdateGOOS       = runtime.GOOS
	selfUpdateGOARCH     = runtime.GOARCH
)

func DetectSelfUpdateCapability(desktopMode bool) SelfUpdateCapability {
	capability, _ := detectSelfUpdateCapability(desktopMode)
	return capability
}

// Return the checked executable alongside the public capability so Start uses
// the same resolved path for the ownership check and replacement.
func detectSelfUpdateCapability(desktopMode bool) (SelfUpdateCapability, string) {
	if detectDockerFn() {
		return SelfUpdateCapability{UpdateMethod: "docker", DisabledReason: "docker"}, ""
	}
	exe, err := resolveExecutableFn()
	if err != nil {
		return SelfUpdateCapability{UpdateMethod: "manual", DisabledReason: "executable_path_unavailable"}, ""
	}
	dir := filepath.Dir(exe)
	if selfUpdateGOOS == "linux" {
		switch detectLinuxPkgOwnerFn(exe) {
		case "deb":
			return SelfUpdateCapability{InstallDir: dir, UpdateMethod: "deb", DisabledReason: "managed_by_dpkg"}, exe
		case "rpm":
			return SelfUpdateCapability{InstallDir: dir, UpdateMethod: "rpm", DisabledReason: "managed_by_rpm"}, exe
		}
	}
	if _, _, err := selfUpdateAssetName(desktopMode, selfUpdateGOOS, selfUpdateGOARCH); err != nil {
		return SelfUpdateCapability{InstallDir: dir, UpdateMethod: "unsupported", DisabledReason: "unsupported_platform"}, exe
	}
	if selfUpdateGOOS == "darwin" && desktopMode {
		slashExe := filepath.ToSlash(exe)
		idx := strings.Index(slashExe, ".app/")
		if idx < 0 {
			return SelfUpdateCapability{InstallDir: dir, UpdateMethod: "manual", DisabledReason: "unsupported_layout"}, exe
		}
		dir = filepath.Dir(exe[:idx+4])
	}
	if !installDirWritableFn(dir) {
		return SelfUpdateCapability{InstallDir: dir, UpdateMethod: "manual", DisabledReason: "install_dir_not_writable"}, exe
	}
	return SelfUpdateCapability{InstallDir: dir, CanSelfUpdate: true, UpdateMethod: "in_place"}, exe
}

type SelfUpdateState string

const (
	UpdateIdle        SelfUpdateState = "idle"
	UpdateDownloading SelfUpdateState = "downloading"
	UpdateVerifying   SelfUpdateState = "verifying"
	UpdateApplying    SelfUpdateState = "applying"
	UpdateRestarting  SelfUpdateState = "restarting"
	UpdateDone        SelfUpdateState = "done"
	UpdateError       SelfUpdateState = "error"
)

type SelfUpdateStatus struct {
	State           SelfUpdateState `json:"state"`
	TargetVersion   string          `json:"target_version,omitempty"`
	ProgressPercent int             `json:"progress_percent"`
	Message         string          `json:"message,omitempty"`
	Error           string          `json:"error,omitempty"`
}

type SelfUpdater struct {
	broker           *EventBroker
	logger           *LogManager
	desktopMode      bool
	downloadBaseURL  string
	httpClient       *http.Client
	onRequestRestart func()

	mu      sync.Mutex
	running bool
	status  SelfUpdateStatus
}

func NewSelfUpdater(broker *EventBroker, logger *LogManager, desktopMode bool, onRequestRestart func()) *SelfUpdater {
	return &SelfUpdater{
		broker:           broker,
		logger:           logger,
		desktopMode:      desktopMode,
		downloadBaseURL:  defaultReleaseDownloadBase,
		httpClient:       &http.Client{Timeout: 5 * time.Minute},
		onRequestRestart: onRequestRestart,
		status:           SelfUpdateStatus{State: UpdateIdle},
	}
}

func (u *SelfUpdater) Status() SelfUpdateStatus {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.status
}

func (u *SelfUpdater) setStatus(st SelfUpdateStatus) {
	u.mu.Lock()
	u.status = st
	u.mu.Unlock()
	if u.broker != nil {
		u.broker.Publish("update_progress", st)
	}
}

// CleanupOldExecutable removes any leftover *.old executable created during
// a previous Windows in-place self-update. Best-effort and silent.
func CleanupOldExecutable() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	oldPath := exe + ".old"
	if _, err := os.Stat(oldPath); err == nil {
		_ = os.Remove(oldPath)
	}
}

func selfUpdateAssetName(desktopMode bool, goos, goarch string) (archiveName, binaryName string, err error) {
	if desktopMode {
		switch {
		case goos == "windows" && goarch == "amd64":
			return "ipgw-gui-windows-amd64.zip", "ipgw-gui.exe", nil
		case goos == "darwin" && goarch == "arm64":
			return "ipgw-gui-darwin-arm64.zip", "IPGW-Meta.app", nil
		case goos == "linux" && goarch == "amd64":
			return "ipgw-gui-linux-amd64.tar.gz", "ipgw-gui", nil
		default:
			return "", "", fmt.Errorf("no prebuilt desktop GUI package for %s/%s", goos, goarch)
		}
	}
	switch {
	case goos == "windows" && goarch == "amd64":
		return "ipgw-web-windows-amd64.zip", "ipgw-web.exe", nil
	case goos == "darwin" && goarch == "arm64":
		return "ipgw-web-darwin-arm64.tar.gz", "ipgw-web", nil
	case goos == "linux" && goarch == "amd64":
		return "ipgw-web-linux-amd64.tar.gz", "ipgw-web", nil
	case goos == "linux" && goarch == "arm64":
		return "ipgw-web-linux-arm64.tar.gz", "ipgw-web", nil
	default:
		return "", "", fmt.Errorf("no prebuilt WebUI package for %s/%s", goos, goarch)
	}
}

func (u *SelfUpdater) Start(targetVersion string) (SelfUpdateStatus, error) {

	ver := strings.TrimSpace(targetVersion)
	if !reUITag.MatchString(ver) {
		return SelfUpdateStatus{}, fmt.Errorf("invalid UI release tag: %q", ver)
	}

	capability, exePath := detectSelfUpdateCapability(u.desktopMode)
	if !capability.CanSelfUpdate {
		switch capability.DisabledReason {
		case "docker":
			return SelfUpdateStatus{}, errors.New("in-app self-update is disabled in Docker containers; run docker compose pull && docker compose up -d")
		case "install_dir_not_writable":
			return SelfUpdateStatus{}, fmt.Errorf("install directory %s is not writable; please update manually or via install script", capability.InstallDir)
		case "executable_path_unavailable":
			return SelfUpdateStatus{}, errors.New("cannot resolve executable path; please update manually")
		case "unsupported_platform":
			return SelfUpdateStatus{}, fmt.Errorf("no prebuilt update for %s/%s", selfUpdateGOOS, selfUpdateGOARCH)
		default:
			return SelfUpdateStatus{}, fmt.Errorf("executable is managed by the %s package manager; update the installed package", capability.UpdateMethod)
		}
	}
	archiveName, binaryName, err := selfUpdateAssetName(u.desktopMode, selfUpdateGOOS, selfUpdateGOARCH)
	if err != nil {
		return SelfUpdateStatus{}, err
	}

	u.mu.Lock()
	if u.running {
		cur := u.status
		u.mu.Unlock()
		return cur, nil
	}
	u.running = true
	u.status = SelfUpdateStatus{
		State:           UpdateDownloading,
		TargetVersion:   ver,
		ProgressPercent: 0,
		Message:         "正在获取校验文件 SHA256SUMS…",
	}
	cur := u.status
	u.mu.Unlock()

	if u.broker != nil {
		u.broker.Publish("update_progress", cur)
	}

	go u.run(ver, archiveName, binaryName, exePath)
	return cur, nil
}

func (u *SelfUpdater) run(ver, archiveName, binaryName, exePath string) {
	defer func() {
		u.mu.Lock()
		u.running = false
		u.mu.Unlock()
	}()

	fail := func(err error) {
		if u.logger != nil {
			u.logger.Logf(LogError, "webui", "self-update to %s failed: %v", ver, err)
		}
		u.setStatus(SelfUpdateStatus{
			State:         UpdateError,
			TargetVersion: ver,
			Message:       "更新失败",
			Error:         err.Error(),
		})
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	baseURL := strings.TrimRight(u.downloadBaseURL, "/") + "/" + ver
	if !strings.HasPrefix(baseURL, "https://") && !strings.HasPrefix(baseURL, "http://127.0.0.1") {
		fail(errors.New("refusing non-HTTPS update download URL"))
		return
	}

	// 1. Download SHA256SUMS
	sums, err := u.fetchChecksums(ctx, baseURL+"/SHA256SUMS")
	if err != nil {
		fail(fmt.Errorf("download SHA256SUMS: %w", err))
		return
	}
	expectedHash, ok := sums[archiveName]
	if !ok || len(expectedHash) != 64 {
		fail(fmt.Errorf("archive %s not listed in SHA256SUMS for %s", archiveName, ver))
		return
	}

	// 2. Download archive to temp dir with streaming progress
	tmpDir, err := os.MkdirTemp("", "ipgw-selfupdate-*")
	if err != nil {
		fail(fmt.Errorf("create temp dir: %w", err))
		return
	}
	defer os.RemoveAll(tmpDir)

	archivePath := filepath.Join(tmpDir, archiveName)
	actualHash, err := u.downloadArchiveWithProgress(ctx, baseURL+"/"+archiveName, archivePath, ver)
	if err != nil {
		fail(fmt.Errorf("download %s: %w", archiveName, err))
		return
	}

	// 3. Verify SHA256
	u.setStatus(SelfUpdateStatus{
		State:           UpdateVerifying,
		TargetVersion:   ver,
		ProgressPercent: 95,
		Message:         "正在校验 SHA256 完整性…",
	})
	if !strings.EqualFold(actualHash, expectedHash) {
		fail(fmt.Errorf("SHA256 mismatch for %s", archiveName))
		return
	}

	// 4. Extract & apply replacement
	u.setStatus(SelfUpdateStatus{
		State:           UpdateApplying,
		TargetVersion:   ver,
		ProgressPercent: 98,
		Message:         "正在替换程序文件…",
	})
	if err := u.applyArchive(archivePath, binaryName, exePath, tmpDir); err != nil {
		fail(err)
		return
	}

	if u.logger != nil {
		u.logger.Logf(LogInfo, "webui", "self-update to %s applied successfully, restarting", ver)
	}
	u.setStatus(SelfUpdateStatus{
		State:           UpdateRestarting,
		TargetVersion:   ver,
		ProgressPercent: 100,
		Message:         "更新完成，正在重新启动…",
	})

	// Brief pause so SSE delivers the restarting event before exit.
	time.Sleep(400 * time.Millisecond)

	if u.desktopMode {
		_ = launchUpdatedApp(exePath, true)
	}
	if u.onRequestRestart != nil {
		u.onRequestRestart()
	}
}

func (u *SelfUpdater) fetchChecksums(ctx context.Context, url string) (map[string]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "IPGW-Meta-Updater/1")
	resp, err := u.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	out := make(map[string]string)
	for _, line := range strings.Split(string(body), "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) >= 2 && len(fields[0]) == 64 {
			name := strings.TrimPrefix(fields[1], "*")
			out[name] = strings.ToLower(fields[0])
		}
	}
	return out, nil
}

func (u *SelfUpdater) downloadArchiveWithProgress(ctx context.Context, url, destPath, ver string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "IPGW-Meta-Updater/1")
	resp, err := u.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > maxSelfUpdateArchiveBytes {
		return "", errors.New("release archive exceeds maximum allowed size")
	}

	f, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	defer f.Close()

	hasher := sha256.New()
	reader := io.LimitReader(resp.Body, maxSelfUpdateArchiveBytes+1)
	buf := make([]byte, 32*1024)
	var written int64
	lastPct := -1

	for {
		n, rErr := reader.Read(buf)
		if n > 0 {
			written += int64(n)
			if written > maxSelfUpdateArchiveBytes {
				return "", errors.New("release archive exceeds maximum allowed size")
			}
			if _, wErr := f.Write(buf[:n]); wErr != nil {
				return "", wErr
			}
			_, _ = hasher.Write(buf[:n])
			if resp.ContentLength > 0 {
				pct := int(written * 92 / resp.ContentLength)
				if pct > 92 {
					pct = 92
				}
				if pct != lastPct {
					lastPct = pct
					u.setStatus(SelfUpdateStatus{
						State:           UpdateDownloading,
						TargetVersion:   ver,
						ProgressPercent: pct,
						Message:         fmt.Sprintf("正在下载更新包（%d%%）…", pct),
					})
				}
			}
		}
		if rErr == io.EOF {
			break
		}
		if rErr != nil {
			return "", rErr
		}
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func (u *SelfUpdater) applyArchive(archivePath, binaryName, exePath, tmpDir string) error {
	if runtime.GOOS == "darwin" && binaryName == "IPGW-Meta.app" {
		return replaceMacAppBundle(archivePath, exePath, tmpDir)
	}

	extractedBin := filepath.Join(tmpDir, binaryName)
	if strings.HasSuffix(archivePath, ".zip") {
		if err := extractSingleFromZip(archivePath, binaryName, extractedBin); err != nil {
			return err
		}
	} else if strings.HasSuffix(archivePath, ".tar.gz") {
		if err := extractSingleFromTarGz(archivePath, binaryName, extractedBin); err != nil {
			return err
		}
	} else {
		return fmt.Errorf("unsupported archive format: %s", archivePath)
	}

	return replaceExecutableInPlace(extractedBin, exePath)
}

func replaceExecutableInPlace(newBinPath, targetExe string) error {
	dir := filepath.Dir(targetExe)
	staged := filepath.Join(dir, "."+filepath.Base(targetExe)+".new")
	if err := copyFileAtomic(newBinPath, staged, 0o755); err != nil {
		return fmt.Errorf("stage new executable: %w", err)
	}
	defer os.Remove(staged)

	if runtime.GOOS == "windows" {
		oldPath := targetExe + ".old"
		_ = os.Remove(oldPath)
		if err := os.Rename(targetExe, oldPath); err != nil {
			return fmt.Errorf("rename running executable: %w", err)
		}
		if err := os.Rename(staged, targetExe); err != nil {
			_ = os.Rename(oldPath, targetExe) // rollback
			return fmt.Errorf("install new executable: %w", err)
		}
		return nil
	}

	if err := os.Rename(staged, targetExe); err != nil {
		return fmt.Errorf("replace executable: %w", err)
	}
	return nil
}

func replaceMacAppBundle(zipPath, exePath, tmpDir string) error {
	// Expect exePath like ~/Applications/IPGW-Meta.app/Contents/MacOS/ipgw-gui
	idx := strings.Index(exePath, ".app"+string(filepath.Separator))
	if idx < 0 {
		return errors.New("macOS self-update requires running inside IPGW-Meta.app")
	}
	appBundle := exePath[:idx+4]
	parentDir := filepath.Dir(appBundle)
	if !installDirWritableFn(parentDir) {
		return fmt.Errorf("directory %s is not writable", parentDir)
	}
	extractDir := filepath.Join(tmpDir, "mac-app")
	if err := extractZipSafe(zipPath, extractDir); err != nil {
		return err
	}
	newApp := filepath.Join(extractDir, "IPGW-Meta.app")
	if _, err := os.Stat(newApp); err != nil {
		return errors.New("IPGW-Meta.app not found inside archive")
	}
	oldApp := appBundle + ".old"
	_ = os.RemoveAll(oldApp)
	if err := os.Rename(appBundle, oldApp); err != nil {
		return err
	}
	if err := os.Rename(newApp, appBundle); err != nil {
		_ = os.Rename(oldApp, appBundle)
		return err
	}
	_ = os.RemoveAll(oldApp)
	return nil
}

func buildLaunchUpdatedAppCommand(goos, exePath string, desktopMode bool, waitPID int) (string, []string) {
	var desktopArgs []string
	if desktopMode {
		desktopArgs = append(desktopArgs, "--show")
		if waitPID > 0 {
			desktopArgs = append(desktopArgs, "--wait-pid", strconv.Itoa(waitPID))
		}
	}
	if goos == "darwin" {
		if idx := strings.Index(exePath, ".app/"); idx >= 0 {
			appBundle := exePath[:idx+4]
			if len(desktopArgs) > 0 {
				return "open", append([]string{"-n", appBundle, "--args"}, desktopArgs...)
			}
			return "open", []string{"-n", appBundle}
		}
	}
	if len(desktopArgs) > 0 {
		return exePath, desktopArgs
	}
	return exePath, nil
}

func launchUpdatedApp(exePath string, desktopMode bool) error {
	name, args := buildLaunchUpdatedAppCommand(runtime.GOOS, filepath.ToSlash(exePath), desktopMode, os.Getpid())
	if name == filepath.ToSlash(exePath) {
		name = exePath
	}
	cmd := exec.Command(name, args...)
	configureDetachedLaunch(cmd)
	return cmd.Start()
}

func extractSingleFromZip(zipPath, wantedName, destPath string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if filepath.Base(f.Name) == wantedName && !f.FileInfo().IsDir() {
			rc, err := f.Open()
			if err != nil {
				return err
			}
			defer rc.Close()
			return writeLimitedFile(rc, destPath, 0o755, maxSelfUpdateBinaryBytes)
		}
	}
	return fmt.Errorf("binary %s not found in zip archive", wantedName)
}

func extractSingleFromTarGz(tgzPath, wantedName, destPath string) error {
	f, err := os.Open(tgzPath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag == tar.TypeReg && filepath.Base(hdr.Name) == wantedName {
			return writeLimitedFile(tr, destPath, 0o755, maxSelfUpdateBinaryBytes)
		}
	}
	return fmt.Errorf("binary %s not found in tar.gz archive", wantedName)
}

func extractZipSafe(zipPath, destDir string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()
	cleanDest := filepath.Clean(destDir)
	for _, f := range zr.File {
		target := filepath.Join(cleanDest, f.Name)
		if !strings.HasPrefix(filepath.Clean(target), cleanDest+string(filepath.Separator)) {
			return errors.New("unsafe zip entry path")
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		err = writeLimitedFile(rc, target, f.Mode(), maxSelfUpdateBinaryBytes)
		_ = rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func writeLimitedFile(r io.Reader, dest string, mode os.FileMode, limit int64) error {
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	defer out.Close()
	n, err := io.Copy(out, io.LimitReader(r, limit+1))
	if err != nil {
		return err
	}
	if n > limit {
		return errors.New("extracted file exceeds safety limit")
	}
	return nil
}

func copyFileAtomic(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	return writeLimitedFile(in, dst, mode, maxSelfUpdateBinaryBytes)
}

func (s *Server) handleUpdateStatus(w http.ResponseWriter, _ *http.Request) {
	writeOKJSON(w, http.StatusOK, s.selfUpdater.Status())
}

func (s *Server) handleUpdateApply(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version string `json:"version"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_argument", "invalid JSON request body", false)
		return
	}
	st, err := s.selfUpdater.Start(req.Version)
	if err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "update_error", err.Error(), false)
		return
	}
	writeOKJSON(w, http.StatusAccepted, st)
}
