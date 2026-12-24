package updater

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/UnbalancedCat/ipgw-meta/internal/exepath"
)

const (
	layoutMarker = ".ipgw-meta-layout"
	layoutLock   = ".ipgw-meta-lock"
)

var (
	unixVersionDirectory    = regexp.MustCompile(`^[0-9a-f]{16}-[0-9]{14}-[0-9]+$`)
	windowsVersionDirectory = regexp.MustCompile(`^[0-9a-f]{16}-[0-9]{14}-[0-9a-f]{8}$`)
)

type installerLayout struct {
	installRoot   string
	binDir        string
	activeVersion string
}

type layoutRecord struct {
	installerLayout
	pathOwned bool
}

func (c *Client) executablePaths() (string, string, error) {
	raw := c.opts.ExecutablePath
	if raw == "" {
		var err error
		raw, err = os.Executable()
		if err != nil {
			return "", "", err
		}
	}
	raw, err := filepath.Abs(raw)
	if err != nil {
		return "", "", err
	}
	resolved, err := filepath.EvalSymlinks(raw)
	if err != nil {
		return "", "", err
	}
	return raw, resolved, nil
}

// A missing layout and a damaged layout require different handling. Only the
// former permits writing the original executable's directory as standalone.
func (c *Client) detectInstallerLayout(rawExe, resolvedExe, platform string) (*installerLayout, error) {
	goos := c.opts.GOOS
	binDir := filepath.Dir(resolvedExe)
	roots := make(map[string]string)
	addRoot := func(root string) {
		key := root
		if goos == "windows" {
			key = strings.ToLower(key)
		}
		roots[key] = root
	}
	resolvedRoot := managedRootForExecutable(resolvedExe, goos)
	if resolvedRoot != "" {
		addRoot(resolvedRoot)
	}
	invocation := c.opts.InvokedPath
	if invocation == "" && c.opts.ExecutablePath == "" {
		invocation = os.Args[0]
	}
	invokedBins := []string{filepath.Dir(rawExe), os.Getenv(exepath.LauncherBinEnvironment), exepath.InvokedDir(resolvedExe, invocation)}
	if goos != "windows" {
		for _, candidate := range invokedBins {
			for _, root := range unixRootsFromLinks(candidate, resolvedExe, goos) {
				addRoot(root)
			}
		}
	}
	var binRecord *layoutRecord
	if goos == "windows" && resolvedRoot == "" {
		var err error
		binRecord, err = readLayoutRecord(binDir, goos)
		if err != nil {
			return nil, layoutError("Windows entry directory has invalid installation metadata")
		}
		if binRecord != nil {
			if !samePath(binRecord.binDir, binDir, goos) {
				return nil, layoutError("Windows entry directory does not match its installation metadata")
			}
			addRoot(binRecord.installRoot)
		}
		for _, root := range windowsRootCandidates(binDir) {
			if hasLayoutEntry(root, "active") || hasLayoutEntry(root, "versions") {
				addRoot(root)
			}
		}
		// Old Windows installers did not write metadata. NTFS can still identify
		// custom installations by the version names of the original hard links.
		for _, name := range expectedBinaryNames(goos) {
			links, err := installedHardLinks(filepath.Join(binDir, name))
			if err != nil {
				return nil, fmt.Errorf("inspect Windows CLI hard links: %w", err)
			}
			for _, link := range links {
				if samePath(filepath.Base(link), name, goos) {
					if root := managedRootForExecutable(link, goos); root != "" {
						addRoot(root)
					}
				}
			}
		}
	} else if goos != "windows" && hasLayoutEntry(binDir, layoutMarker) {
		// The per-version marker without its versioned structure is not a
		// standalone installation.
		if len(roots) == 0 {
			return nil, layoutError("installation metadata is outside a managed version directory")
		}
	}
	if len(roots) == 0 {
		return nil, nil
	}
	if len(roots) != 1 {
		return nil, layoutError("the CLI entries refer to more than one installation")
	}

	var root string
	for _, root = range roots {
	}
	versionDir, err := managedActive(root, goos)
	if err != nil {
		return nil, err
	}
	if !validActiveManifest(versionDir, platform, goos) {
		return nil, layoutError("active version files do not match the installed CLI manifest")
	}
	name := filepath.Base(resolvedExe)
	if !isBinaryName(name, goos) || !sameFile(resolvedExe, filepath.Join(versionDir, name)) {
		return nil, layoutError("the running CLI does not belong to the active version; use the installer to repair the installation")
	}
	versionRecord, err := readLayoutRecord(versionDir, goos)
	if err != nil {
		return nil, layoutError("active version has invalid installation metadata")
	}
	if versionRecord != nil {
		if !samePath(root, versionRecord.installRoot, goos) ||
			!managedBinMatches(versionRecord.binDir, root, versionDir, goos) {
			return nil, layoutError("the recorded binary directory does not match the active installation")
		}
		if goos == "windows" {
			mirror, err := readLayoutRecord(versionRecord.binDir, goos)
			if err != nil || mirror == nil || mirror.pathOwned != versionRecord.pathOwned ||
				!samePath(mirror.installRoot, root, goos) || !samePath(mirror.binDir, versionRecord.binDir, goos) {
				return nil, layoutError("Windows installation metadata is missing or inconsistent")
			}
		}
		versionRecord.activeVersion = filepath.Base(versionDir)
		return &versionRecord.installerLayout, nil
	}
	if binRecord != nil {
		return nil, layoutError("the active version has no corresponding installation metadata")
	}
	if goos == "windows" && !samePath(binDir, versionDir, goos) {
		if !managedBinMatches(binDir, root, versionDir, goos) {
			return nil, layoutError("Windows entry files do not match the managed active version")
		}
		return &installerLayout{installRoot: root, binDir: binDir, activeVersion: filepath.Base(versionDir)}, nil
	}

	for _, candidate := range invokedBins {
		if canonicalBin := provedBin(candidate, root, versionDir, goos); canonicalBin != "" {
			return &installerLayout{installRoot: root, binDir: canonicalBin, activeVersion: filepath.Base(versionDir)}, nil
		}
	}
	if explicitBin := os.Getenv("IPGW_BIN_DIR"); explicitBin != "" {
		if canonicalBin := provedBin(explicitBin, root, versionDir, goos); canonicalBin != "" {
			return &installerLayout{installRoot: root, binDir: canonicalBin, activeVersion: filepath.Base(versionDir)}, nil
		}
		return nil, layoutError("IPGW_BIN_DIR does not match the active installation")
	}

	binCandidates := filepath.SplitList(os.Getenv("PATH"))
	if goos == "windows" {
		links, err := installedHardLinks(filepath.Join(versionDir, name))
		if err != nil {
			return nil, fmt.Errorf("inspect Windows CLI hard links: %w", err)
		}
		for _, link := range links {
			if samePath(filepath.Base(link), name, goos) {
				binCandidates = append(binCandidates, filepath.Dir(link))
			}
		}
	}
	binPaths := make(map[string]string)
	for _, candidate := range binCandidates {
		if canonicalBin := provedBin(candidate, root, versionDir, goos); canonicalBin != "" {
			key := canonicalBin
			if goos == "windows" {
				key = strings.ToLower(key)
			}
			binPaths[key] = canonicalBin
		}
	}
	if len(binPaths) != 1 {
		return nil, layoutError("cannot determine one managed binary directory; set IPGW_BIN_DIR to the original directory or rerun the installer with its original paths")
	}
	for _, binDir = range binPaths {
	}
	return &installerLayout{installRoot: root, binDir: binDir, activeVersion: filepath.Base(versionDir)}, nil
}

func layoutError(reason string) error {
	return fmt.Errorf("%w: %s", ErrUnsafeLayout, reason)
}

func hasLayoutEntry(dir, name string) bool {
	_, err := os.Lstat(filepath.Join(dir, name))
	return !errors.Is(err, os.ErrNotExist)
}

func managedRootForExecutable(path, goos string) string {
	dir := filepath.Dir(path)
	versions := filepath.Dir(dir)
	root := filepath.Dir(versions)
	if !samePath(filepath.Base(versions), "versions", goos) || !isBinaryName(filepath.Base(path), goos) {
		return ""
	}
	if !validVersionDirectory(filepath.Base(dir), goos) && !hasLayoutEntry(root, "active") && !hasLayoutEntry(dir, layoutMarker) {
		return ""
	}
	return root
}

func unixRootsFromLinks(bin, executable, goos string) []string {
	if !filepath.IsAbs(bin) {
		return nil
	}
	var roots []string
	for _, name := range expectedBinaryNames(goos) {
		entry := filepath.Join(bin, name)
		target, err := os.Readlink(entry)
		active := filepath.Dir(target)
		if err == nil && filepath.IsAbs(target) && filepath.Base(target) == name &&
			filepath.Base(active) == "active" && sameFile(entry, executable) {
			roots = append(roots, filepath.Dir(active))
		}
	}
	return roots
}

func validVersionDirectory(name, goos string) bool {
	if goos == "windows" {
		return windowsVersionDirectory.MatchString(name)
	}
	return unixVersionDirectory.MatchString(name)
}

func managedActive(root, goos string) (string, error) {
	versions := filepath.Join(root, "versions")
	active := filepath.Join(root, "active")
	if !realDirectory(root, goos) || !realDirectory(versions, goos) || !isManagedActiveLink(active) {
		return "", layoutError("the installation has no valid active link")
	}
	target, err := os.Readlink(active)
	if err != nil {
		return "", layoutError("the installation has no readable active link")
	}
	if goos != "windows" {
		if target != "versions/"+filepath.Base(target) {
			return "", layoutError("the active link does not point directly into versions")
		}
		target = filepath.Join(root, target)
	}
	if !samePath(filepath.Dir(target), versions, goos) || !validVersionDirectory(filepath.Base(target), goos) ||
		!realDirectory(target, goos) {
		return "", layoutError("the active link does not point to a real managed version directory")
	}
	return target, nil
}

func readLayoutRecord(dir, goos string) (*layoutRecord, error) {
	raw, err := readLayoutFile(filepath.Join(dir, layoutMarker), 16<<10)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(raw), "\n")
	if len(lines) != 5 || lines[0] != "schema_version=1" || lines[4] != "" {
		return nil, errors.New("invalid CLI installation metadata")
	}
	root, rootOK := strings.CutPrefix(lines[1], "install_root=")
	bin, binOK := strings.CutPrefix(lines[2], "bin_dir=")
	owned, ownedOK := strings.CutPrefix(lines[3], "path_owned=")
	if !rootOK || !binOK || !ownedOK || (owned != "0" && owned != "1") ||
		!filepath.IsAbs(root) || !filepath.IsAbs(bin) || filepath.Clean(root) != root || filepath.Clean(bin) != bin ||
		strings.ContainsAny(root+bin, "\r\x00") || pathsOverlap(root, bin, goos) {
		return nil, errors.New("invalid CLI installation paths")
	}
	return &layoutRecord{installerLayout{installRoot: root, binDir: bin}, owned == "1"}, nil
}

func pathsOverlap(left, right, goos string) bool {
	under := func(parent, child string) bool {
		for {
			if samePath(parent, child, goos) {
				return true
			}
			ancestor := filepath.Dir(child)
			if ancestor == child {
				return false
			}
			child = ancestor
		}
	}
	return under(left, right) || under(right, left)
}

func realDirectory(path, goos string) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		return false
	}
	resolved, err := filepath.EvalSymlinks(path)
	return err == nil && samePath(path, resolved, goos)
}

func samePath(left, right, goos string) bool {
	left, right = filepath.Clean(left), filepath.Clean(right)
	if goos == "windows" {
		return strings.EqualFold(left, right)
	}
	return left == right
}

func isBinaryName(name, goos string) bool {
	for _, expected := range expectedBinaryNames(goos) {
		if samePath(name, expected, goos) {
			return true
		}
	}
	return false
}

func provedBin(candidate, root, versionDir, goos string) string {
	if !filepath.IsAbs(candidate) {
		return ""
	}
	canonical, err := filepath.EvalSymlinks(candidate)
	if err == nil && managedBinMatches(canonical, root, versionDir, goos) {
		return canonical
	}
	return ""
}

func managedBinMatches(bin, root, versionDir, goos string) bool {
	if pathsOverlap(root, bin, goos) || !realDirectory(bin, goos) {
		return false
	}
	for _, name := range expectedBinaryNames(goos) {
		path := filepath.Join(bin, name)
		if goos == "windows" {
			entry, err := os.Lstat(path)
			if err != nil || !entry.Mode().IsRegular() || !sameFile(path, filepath.Join(versionDir, name)) {
				return false
			}
			continue
		}
		target, err := os.Readlink(path)
		if err != nil || target != filepath.Join(root, "active", name) ||
			!sameFile(path, filepath.Join(versionDir, name)) {
			return false
		}
	}
	return true
}

func sameFile(left, right string) bool {
	a, errA := os.Stat(left)
	b, errB := os.Stat(right)
	return errA == nil && errB == nil && a.Mode().IsRegular() && b.Mode().IsRegular() && os.SameFile(a, b)
}

func readLayoutFile(path string, limit int64) ([]byte, error) {
	entry, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !entry.Mode().IsRegular() {
		return nil, errors.New("installation metadata is not a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	current, err := f.Stat()
	if err != nil || !os.SameFile(entry, current) || !current.Mode().IsRegular() {
		return nil, errors.New("installation metadata changed while opening")
	}
	return readBounded(f, limit)
}

func validActiveManifest(versionDir, platform, goos string) bool {
	raw, err := readLayoutFile(filepath.Join(versionDir, "bundle-manifest.json"), maxChecksumsBytes)
	if err != nil {
		return false
	}
	var manifest bundleManifest
	if json.Unmarshal(raw, &manifest) != nil || manifest.SchemaVersion != 1 ||
		manifest.Product != "ipgw-meta" || manifest.Module != "github.com/UnbalancedCat/ipgw-meta" ||
		manifest.Layout != "versioned-bundle-v1" || manifest.Platform != platform {
		return false
	}
	names := expectedBinaryNames(goos)
	if len(manifest.Entries) != len(names) {
		return false
	}
	for i, name := range names {
		entry := manifest.Entries[i]
		path := filepath.Join(versionDir, name)
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || entry.Path != name || info.Size() != entry.Size ||
			entry.Size <= 0 || entry.Size > maxEntryBytes {
			return false
		}
		hash, size, err := hashAndSizeFile(path)
		if err != nil || size != entry.Size || !strings.EqualFold(hash, entry.SHA256) {
			return false
		}
	}
	return true
}
