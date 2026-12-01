package cli

import (
	"runtime/debug"
	"strings"
)

const (
	develVersion = "(devel)"
	devVersion   = "dev"
)

func (b BuildInfo) String() string {
	version := b.Version
	if version == "" {
		version = devVersion
	}

	var details []string
	if b.Commit != "" {
		details = append(details, "commit "+b.Commit)
	}
	if b.Date != "" {
		details = append(details, "built "+b.Date)
	}
	if len(details) == 0 {
		return version
	}

	return version + " (" + strings.Join(details, ", ") + ")"
}

// WithModuleBuildInfo fills in what `go install …@latest` builds lack, as they do not set -ldflags.
func (b BuildInfo) WithModuleBuildInfo() BuildInfo {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return b
	}

	return b.withModuleBuildInfo(bi)
}

func (b BuildInfo) withModuleBuildInfo(bi *debug.BuildInfo) BuildInfo {
	if (b.Version == "" || b.Version == devVersion) && bi.Main.Version != "" && bi.Main.Version != develVersion {
		b.Version = bi.Main.Version
	}
	for _, setting := range bi.Settings {
		switch setting.Key {
		case "vcs.revision":
			if b.Commit == "" {
				b.Commit = setting.Value
			}
		case "vcs.time":
			if b.Date == "" {
				b.Date = setting.Value
			}
		}
	}

	return b
}
