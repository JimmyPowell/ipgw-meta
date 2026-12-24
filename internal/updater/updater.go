package updater

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultLatestReleaseURL = "https://api.github.com/repos/UnbalancedCat/ipgw-meta/releases/latest"

	maxMetadataBytes  = 1 << 20   // 1 MiB
	maxChecksumsBytes = 64 << 10  // 64 KiB
	maxScriptBytes    = 1 << 20   // 1 MiB
	maxBundleBytes    = 100 << 20 // 100 MiB
	maxEntryBytes     = 64 << 20  // 64 MiB
	maxExtractTotal   = 100 << 20 // 100 MiB
	maxArchiveEntries = 32
	userAgent         = "IPGW-Meta-Updater/1 (+https://github.com/UnbalancedCat/ipgw-meta)"
)

var (
	ErrInsecureURL       = errors.New("update URL must use HTTPS on an allowed GitHub host")
	ErrInvalidVersion    = errors.New("release version is not a valid stable SemVer tag")
	ErrAssetNotFound     = errors.New("required release asset was not found for this platform")
	ErrChecksumMismatch  = errors.New("downloaded asset failed SHA-256 verification")
	ErrManifestInvalid   = errors.New("release bundle manifest failed verification")
	ErrArchiveUnsafe     = errors.New("release archive contains unsafe or unexpected entries")
	ErrSizeLimitExceeded = errors.New("downloaded or extracted update exceeded safe size limit")

	// The remaining errors describe this computer, so another download cannot fix them.
	ErrUnsafeLayout  = errors.New("refusing CLI self-update")
	ErrInstallFailed = errors.New("the update could not be installed on this computer")
	// ErrStateUnconfirmed accompanies another error once files may have changed
	// and a complete rollback is not known. The previous version may be gone.
	ErrStateUnconfirmed = errors.New("the installed version could not be confirmed after the failure")
)

type Options struct {
	CurrentVersion   string
	GOOS             string
	GOARCH           string
	LatestReleaseURL string
	ExecutablePath   string
	InvokedPath      string // optional invocation path, validated against the executable
	HTTPClient       *http.Client
	Progress         io.Writer // optional stderr writer for human TTY progress; nil disables progress output
	AllowCustomHosts bool      // for synthetic httptest.NewTLSServer unit tests only
	FailAfterEntry   int       // 0 disables failpoint; 1..3 injects standalone apply failure for rollback tests
}

type CheckResult struct {
	CurrentVersion  string `json:"current_version"`
	LatestVersion   string `json:"latest_version"`
	UpdateAvailable bool   `json:"update_available"`
	Platform        string `json:"platform"`
	AssetName       string `json:"asset_name"`
	ReleaseURL      string `json:"release_url,omitempty"`
	assetURL        string
	checksumsURL    string
	installerName   string
	installerURL    string
}

type ApplyResult struct {
	Outcome        string `json:"outcome"` // "up_to_date" | "updated"
	CurrentVersion string `json:"current_version"`
	TargetVersion  string `json:"target_version"`
	Platform       string `json:"platform"`
	Layout         string `json:"layout"` // "installer" | "standalone"
	UpdatedEntries int    `json:"updated_entries,omitempty"`
	SHA256         string `json:"sha256,omitempty"`
}

type githubRelease struct {
	TagName    string        `json:"tag_name"`
	HTMLURL    string        `json:"html_url"`
	Draft      bool          `json:"draft"`
	Prerelease bool          `json:"prerelease"`
	Assets     []githubAsset `json:"assets"`
}

type githubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

type Client struct {
	opts Options
	http *http.Client
}

func New(opts Options) *Client {
	if opts.GOOS == "" {
		opts.GOOS = runtime.GOOS
	}
	if opts.GOARCH == "" {
		opts.GOARCH = runtime.GOARCH
	}
	if opts.LatestReleaseURL == "" {
		opts.LatestReleaseURL = DefaultLatestReleaseURL
	}
	client := opts.HTTPClient
	if client == nil {
		tr := &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			ForceAttemptHTTP2:     true,
			TLSHandshakeTimeout:   15 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
			IdleConnTimeout:       60 * time.Second,
		}
		client = &http.Client{
			Transport: tr,
			Timeout:   5 * time.Minute,
		}
	}
	wrapped := *client
	allowCustom := opts.AllowCustomHosts
	wrapped.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		return validateDownloadURL(req.URL, allowCustom)
	}
	return &Client{opts: opts, http: &wrapped}
}

func platformArchiveName(goos, goarch string) string {
	ext := ".tar.gz"
	if goos == "windows" {
		ext = ".zip"
	}
	return fmt.Sprintf("ipgw-meta-%s-%s%s", goos, goarch, ext)
}

func platformInstallerName(goos string) string {
	if goos == "windows" {
		return "install.ps1"
	}
	return "install.sh"
}

func validateDownloadURL(u *url.URL, allowCustom bool) error {
	if u == nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return ErrInsecureURL
	}
	if allowCustom {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	switch {
	case host == "api.github.com",
		host == "github.com",
		host == "objects.githubusercontent.com",
		host == "release-assets.githubusercontent.com",
		strings.HasSuffix(host, ".githubusercontent.com"):
		return nil
	default:
		return ErrInsecureURL
	}
}

func (c *Client) Check(ctx context.Context) (CheckResult, error) {
	u, err := url.Parse(c.opts.LatestReleaseURL)
	if err != nil {
		return CheckResult{}, ErrInsecureURL
	}
	if err := validateDownloadURL(u, c.opts.AllowCustomHosts); err != nil {
		return CheckResult{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), http.NoBody)
	if err != nil {
		return CheckResult{}, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := c.http.Do(req)
	if err != nil {
		return CheckResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return CheckResult{}, fmt.Errorf("release metadata request failed with status %d", resp.StatusCode)
	}
	data, err := readBounded(resp.Body, maxMetadataBytes)
	if err != nil {
		return CheckResult{}, err
	}
	var rel githubRelease
	if err := json.Unmarshal(data, &rel); err != nil {
		return CheckResult{}, fmt.Errorf("invalid release metadata JSON: %w", err)
	}
	if rel.Draft || rel.Prerelease {
		return CheckResult{}, ErrInvalidVersion
	}
	latestSemver, err := parseSemVer(rel.TagName)
	if err != nil {
		return CheckResult{}, ErrInvalidVersion
	}

	platform := c.opts.GOOS + "-" + c.opts.GOARCH
	archiveName := platformArchiveName(c.opts.GOOS, c.opts.GOARCH)
	installerName := platformInstallerName(c.opts.GOOS)
	res := CheckResult{
		CurrentVersion: normalizeVersionLabel(c.opts.CurrentVersion),
		LatestVersion:  rel.TagName,
		Platform:       platform,
		AssetName:      archiveName,
		ReleaseURL:     rel.HTMLURL,
		installerName:  installerName,
	}

	for _, asset := range rel.Assets {
		switch asset.Name {
		case archiveName:
			res.assetURL = asset.BrowserDownloadURL
		case "SHA256SUMS":
			res.checksumsURL = asset.BrowserDownloadURL
		case installerName:
			res.installerURL = asset.BrowserDownloadURL
		}
	}
	if res.assetURL == "" || res.checksumsURL == "" {
		return CheckResult{}, ErrAssetNotFound
	}

	currentSemver, curErr := parseSemVer(c.opts.CurrentVersion)
	if curErr != nil {
		// dev or non-SemVer builds can always update to latest stable release.
		res.UpdateAvailable = true
	} else {
		res.UpdateAvailable = compareSemVer(latestSemver, currentSemver) > 0
	}
	return res, nil
}

func (c *Client) Apply(ctx context.Context, check CheckResult) (ApplyResult, error) {
	if !check.UpdateAvailable {
		return ApplyResult{
			Outcome:        "up_to_date",
			CurrentVersion: check.CurrentVersion,
			TargetVersion:  check.LatestVersion,
			Platform:       check.Platform,
		}, nil
	}
	if check.assetURL == "" || check.checksumsURL == "" {
		return ApplyResult{}, ErrAssetNotFound
	}

	rawExe, resolvedExe, err := c.executablePaths()
	if err != nil {
		return ApplyResult{}, installError(ctx, err)
	}
	layout, err := c.detectInstallerLayout(rawExe, resolvedExe, check.Platform)
	if err != nil {
		return ApplyResult{}, installError(ctx, err)
	}
	if layout != nil && check.installerURL == "" {
		return ApplyResult{}, ErrAssetNotFound
	}
	if err := checkWritable(layout, resolvedExe); err != nil {
		return ApplyResult{}, err
	}

	if c.opts.Progress != nil {
		_, _ = fmt.Fprintln(c.opts.Progress, "[1/3] Downloading SHA256SUMS...")
	}
	checksumsData, err := c.downloadBytes(ctx, check.checksumsURL, maxChecksumsBytes)
	if err != nil {
		return ApplyResult{}, err
	}
	checksums, err := parseSHA256SUMS(checksumsData)
	if err != nil {
		return ApplyResult{}, err
	}
	expectedBundleHash, ok := checksums[check.AssetName]
	if !ok {
		return ApplyResult{}, ErrChecksumMismatch
	}

	tmpDir, err := os.MkdirTemp("", "ipgw-meta-update-*")
	if err != nil {
		return ApplyResult{}, installError(ctx, err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	_ = os.Chmod(tmpDir, 0o700)

	if c.opts.Progress != nil {
		_, _ = fmt.Fprintf(c.opts.Progress, "[2/3] Downloading %s...\n", check.AssetName)
	}
	archivePath := filepath.Join(tmpDir, check.AssetName)
	actualHash, err := c.downloadFileAndHash(ctx, check.assetURL, archivePath, maxBundleBytes, check.AssetName)
	if err != nil {
		return ApplyResult{}, err
	}
	if !strings.EqualFold(actualHash, expectedBundleHash) {
		return ApplyResult{}, ErrChecksumMismatch
	}

	if c.opts.Progress != nil {
		_, _ = fmt.Fprintln(c.opts.Progress, "[3/3] Verifying SHA-256 and applying update...")
	}
	stageDir := filepath.Join(tmpDir, "stage")
	if err := os.Mkdir(stageDir, 0o700); err != nil {
		return ApplyResult{}, installError(ctx, err)
	}
	if err := extractAndVerifyBundle(archivePath, stageDir, check.LatestVersion, check.Platform, c.opts.GOOS); err != nil {
		return ApplyResult{}, installError(ctx, err)
	}

	if layout != nil {
		expectedScriptHash, hasScriptHash := checksums[check.installerName]
		if !hasScriptHash {
			return ApplyResult{}, ErrChecksumMismatch
		}
		scriptPath := filepath.Join(tmpDir, check.installerName)
		scriptHash, err := c.downloadFileAndHash(ctx, check.installerURL, scriptPath, maxScriptBytes, "")
		if err != nil {
			return ApplyResult{}, err
		}
		if !strings.EqualFold(scriptHash, expectedScriptHash) {
			return ApplyResult{}, ErrChecksumMismatch
		}
		if err := runOfflineInstaller(ctx, c.opts.GOOS, scriptPath, archivePath, actualHash, check.LatestVersion, *layout); err != nil {
			return ApplyResult{}, applyError(ctx, err, layout, resolvedExe)
		}
		return ApplyResult{
			Outcome:        "updated",
			CurrentVersion: check.CurrentVersion,
			TargetVersion:  check.LatestVersion,
			Platform:       check.Platform,
			Layout:         "installer",
			UpdatedEntries: 3,
			SHA256:         actualHash,
		}, nil
	}

	recheckStandalone := func() error {
		currentRaw, currentResolved, err := c.executablePaths()
		if err != nil {
			return err
		}
		if !samePath(resolvedExe, currentResolved, c.opts.GOOS) {
			return layoutError("executable path changed before applying the update")
		}
		layout, err := c.detectInstallerLayout(currentRaw, currentResolved, check.Platform)
		if err == nil && layout != nil {
			return layoutError("a managed installation appeared before applying the update")
		}
		return err
	}
	updatedCount, err := applyStandaloneDirectory(filepath.Dir(resolvedExe), stageDir, c.opts.GOOS, c.opts.FailAfterEntry, recheckStandalone)
	if err != nil {
		return ApplyResult{}, applyError(ctx, err, nil, resolvedExe)
	}
	return ApplyResult{
		Outcome:        "updated",
		CurrentVersion: check.CurrentVersion,
		TargetVersion:  check.LatestVersion,
		Platform:       check.Platform,
		Layout:         "standalone",
		UpdatedEntries: updatedCount,
		SHA256:         actualHash,
	}, nil
}

func (c *Client) downloadBytes(ctx context.Context, rawURL string, limit int64) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, ErrInsecureURL
	}
	if err := validateDownloadURL(u, c.opts.AllowCustomHosts); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), http.NoBody)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download failed with status %d", resp.StatusCode)
	}
	return readBounded(resp.Body, limit)
}

func (c *Client) downloadFileAndHash(ctx context.Context, rawURL, destPath string, limit int64, progressLabel string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", ErrInsecureURL
	}
	if err := validateDownloadURL(u, c.opts.AllowCustomHosts); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), http.NoBody)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download failed with status %d", resp.StatusCode)
	}
	f, err := os.OpenFile(destPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", installError(ctx, err)
	}
	hasher := sha256.New()
	limited := io.LimitReader(resp.Body, limit+1)
	var written int64
	var copyErr error
	if c.opts.Progress != nil && progressLabel != "" {
		pw := &progressWriter{
			w:      c.opts.Progress,
			label:  progressLabel,
			total:  resp.ContentLength,
			start:  time.Now(),
			lastAt: time.Now().Add(-time.Second),
		}
		written, copyErr = io.Copy(io.MultiWriter(f, hasher, pw), limited)
		if copyErr == nil {
			pw.finish()
		}
	} else {
		written, copyErr = io.Copy(io.MultiWriter(f, hasher), limited)
	}
	closeErr := f.Close()
	if copyErr != nil {
		// Only the destination file reports path errors. The rest come from the network.
		var fileErr *os.PathError
		if errors.As(copyErr, &fileErr) {
			return "", installError(ctx, copyErr)
		}
		return "", copyErr
	}
	if closeErr != nil {
		return "", installError(ctx, closeErr)
	}
	if written == 0 || written > limit {
		return "", ErrSizeLimitExceeded
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

type progressWriter struct {
	w       io.Writer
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
		p.render(false)
	}
	return n, nil
}

func (p *progressWriter) finish() {
	p.render(true)
}

func (p *progressWriter) render(done bool) {
	elapsed := time.Since(p.start).Seconds()
	speedStr := formatSpeed(p.written, elapsed)
	curMB := float64(p.written) / (1024 * 1024)
	suffix := "\r"
	if done {
		suffix = "\n"
	}
	if p.total > 0 {
		pct := int(float64(p.written) * 100.0 / float64(p.total))
		if pct > 100 || done {
			pct = 100
		}
		filled := pct / 5
		bar := strings.Repeat("#", filled) + strings.Repeat("-", 20-filled)
		totMB := float64(p.total) / (1024 * 1024)
		_, _ = fmt.Fprintf(p.w, "\r  %s [%s] %3d%% (%.2f / %.2f MB) %s   %s", p.label, bar, pct, curMB, totMB, speedStr, suffix)
	} else {
		_, _ = fmt.Fprintf(p.w, "\r  %s (%.2f MB) %s   %s", p.label, curMB, speedStr, suffix)
	}
}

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

func readBounded(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, ErrSizeLimitExceeded
	}
	return data, nil
}

func parseSHA256SUMS(data []byte) (map[string]string, error) {
	result := make(map[string]string)
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil, ErrChecksumMismatch
		}
		sum := strings.ToLower(fields[0])
		if len(sum) != 64 {
			return nil, ErrChecksumMismatch
		}
		if _, err := hex.DecodeString(sum); err != nil {
			return nil, ErrChecksumMismatch
		}
		name := strings.TrimPrefix(fields[1], "*")
		name = strings.TrimPrefix(name, "./")
		if _, dup := result[name]; dup {
			return nil, ErrChecksumMismatch
		}
		result[name] = sum
	}
	if err := scanner.Err(); err != nil || len(result) == 0 {
		return nil, ErrChecksumMismatch
	}
	return result, nil
}

type semVer struct {
	major int
	minor int
	patch int
}

func parseSemVer(raw string) (semVer, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return semVer{}, ErrInvalidVersion
	}
	nums := make([]int, 3)
	for i, p := range parts {
		if p == "" {
			return semVer{}, ErrInvalidVersion
		}
		for _, r := range p {
			if r < '0' || r > '9' {
				return semVer{}, ErrInvalidVersion
			}
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return semVer{}, ErrInvalidVersion
		}
		nums[i] = n
	}
	return semVer{major: nums[0], minor: nums[1], patch: nums[2]}, nil
}

func compareSemVer(a, b semVer) int {
	if a.major != b.major {
		if a.major > b.major {
			return 1
		}
		return -1
	}
	if a.minor != b.minor {
		if a.minor > b.minor {
			return 1
		}
		return -1
	}
	if a.patch != b.patch {
		if a.patch > b.patch {
			return 1
		}
		return -1
	}
	return 0
}

func normalizeVersionLabel(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "dev"
	}
	return s
}
