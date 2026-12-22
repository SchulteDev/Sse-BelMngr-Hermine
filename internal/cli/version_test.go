package cli

import (
	"bytes"
	"runtime/debug"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testVersion = "1.2.3"
	testDate    = "2026-12-01T10:00:00Z"
)

func TestBuildInfo_String(t *testing.T) {
	assert.Equal(t, devVersion, BuildInfo{}.String())
	assert.Equal(t, testVersion, BuildInfo{Version: testVersion}.String())
	assert.Equal(t, "1.2.3 (commit abc, built 2026-12-01T10:00:00Z)",
		BuildInfo{Version: testVersion, Commit: "abc", Date: testDate}.String())
}

func TestBuildInfo_withModuleBuildInfo(t *testing.T) {
	bi := &debug.BuildInfo{
		Main: debug.Module{Version: "v1.4.0"},
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "0123abc"},
			{Key: "vcs.time", Value: testDate},
		},
	}

	assert.Equal(t, BuildInfo{Version: "v1.4.0", Commit: "0123abc", Date: testDate},
		BuildInfo{Version: devVersion}.withModuleBuildInfo(bi), "go install build")
	assert.Equal(t, BuildInfo{Version: "1.5.0", Commit: "fff", Date: "2026-12-02"},
		BuildInfo{Version: "1.5.0", Commit: "fff", Date: "2026-12-02"}.withModuleBuildInfo(bi), "ldflags win")
	assert.Equal(t, BuildInfo{Version: devVersion},
		BuildInfo{Version: devVersion}.withModuleBuildInfo(&debug.BuildInfo{Main: debug.Module{Version: develVersion}}),
		"local build without VCS information")
	assert.NotPanics(t, func() { _ = BuildInfo{}.WithModuleBuildInfo() })
}

func TestRootCommand_version(t *testing.T) {
	isolateEnvironment(t)
	var out bytes.Buffer
	cmd := newRootCommand(BuildInfo{Version: testVersion, Commit: "abc", Date: "2026-12-01"}, nil)
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--version"})

	require.NoError(t, cmd.ExecuteContext(t.Context()), "--version needs no other flags")
	assert.Equal(t, "Sse-BelMngr-Hermine 1.2.3 (commit abc, built 2026-12-01)\n", out.String())
}
