package webui

import (
	"encoding/hex"
	"runtime/debug"
	"strings"
)

// DefaultCoreVersion is the bundled protocol version shipped by the UI.
const DefaultCoreVersion = "v1.9.5"

// The local preview label must not turn a dev build into a trackable release.
const DevUIVersion = "0.1.23-beta"
const historyIntroVersion = "0.2.1-beta"

func isHistoryIntro(version string) bool {
	return strings.TrimPrefix(strings.TrimSpace(version), "ui-v") == historyIntroVersion
}

// NormalizeCoreVersion returns a trimmed core version string, falling back to
// DefaultCoreVersion when empty or set to the development placeholder "dev".
func NormalizeCoreVersion(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || v == "dev" {
		return DefaultCoreVersion
	}
	return v
}

type buildMetadata struct {
	source   bool
	revision string
}

func currentBuildMetadata(version string) buildMetadata {
	if reUITag.MatchString(strings.TrimSpace(version)) {
		return buildMetadata{}
	}
	info, _ := debug.ReadBuildInfo()
	return buildMetadata{source: true, revision: shortGitRevision(info)}
}

func shortGitRevision(info *debug.BuildInfo) string {
	if info == nil {
		return ""
	}
	var vcs, revision string
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs":
			vcs = setting.Value
		case "vcs.revision":
			revision = setting.Value
		}
	}
	if vcs != "git" || (len(revision) != 40 && len(revision) != 64) {
		return ""
	}
	if _, err := hex.DecodeString(revision); err != nil {
		return ""
	}
	return strings.ToLower(revision[:12])
}
