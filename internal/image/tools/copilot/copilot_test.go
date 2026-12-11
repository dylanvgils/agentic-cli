package copilot

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/script/scripttest"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_ephemeralDirs(t *testing.T) {
	// Act
	dirs := ephemeralDirs()

	// Assert
	assert.Equal(t, []sandbox.EphemeralDir{
		{Path: "/tmp", Size: "1g"},
		{Path: "$CONTAINER_HOME/.cache", Size: "1g"},
	}, dirs)
}

func Test_mounts(t *testing.T) {
	// Act
	mounts := mounts()

	// Assert
	assert.Equal(t, []string{
		"$PWD:/workspace",
		"$TOOL_HOME/tools/copilot:$CONTAINER_HOME/.copilot",
	}, mounts)
}

func TestNew(t *testing.T) {
	t.Run("setup creates the state dir", func(t *testing.T) {
		// Arrange
		dir := t.TempDir()
		copilot := New("test-checksum")

		// Act
		err := copilot.Setup(dir)

		// Assert
		require.NoError(t, err)
		assert.DirExists(t, filepath.Join(dir, tools.ToolsDirName, "copilot"))
	})

	t.Run("reads the latest version from GitHub releases", func(t *testing.T) {
		// Act
		copilot := New("test-checksum")

		// Assert
		assert.Equal(t, tools.LatestVersion{
			Format: tools.VersionGitHub,
			Source: "github/copilot-cli",
		}, copilot.Build.LatestVersion)
	})
}

func TestMarketplacesScript(t *testing.T) {
	// Arrange
	home := t.TempDir()
	marketplaces := filepath.Join(home, "marketplaces")
	require.NoError(t, os.MkdirAll(filepath.Join(marketplaces, "test-kept"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(marketplaces, "test-new"), 0o755))
	log := filepath.Join(home, "copilot.log")
	list := strings.Join([]string{
		"Marketplaces:",
		"  test-kept (Local: " + marketplaces + "/test-kept)",
		"  test-gone (Local: " + marketplaces + "/test-gone)",
		"  test-other (Local: /test-elsewhere/test-other)",
	}, "\n")

	// Act
	scripttest.Run(t, scripttest.Script{
		Text: marketplacesScript,
		Vars: tools.MarketplacesVars(),
		Env: []string{
			scripttest.StubCommand(t, t.TempDir(), "copilot"),
			"HOME=" + home,
			"TEST_LOG=" + log,
			"TEST_LIST=" + list,
			"AGENTIC_MARKETPLACES=test-kept,test-new,test-missing",
		},
	})

	// Assert
	got, err := os.ReadFile(log)
	require.NoError(t, err)
	assert.Equal(t, "plugin marketplace add "+marketplaces+"/test-new\nplugin marketplace remove --force test-gone\n", string(got))
}
