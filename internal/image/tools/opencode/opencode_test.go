package opencode

import (
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_ephemeralDirs(t *testing.T) {
	// Act
	dirs := ephemeralDirs()

	// Assert
	assert.Equal(t, []sandbox.EphemeralDir{{Path: "/tmp", Size: "1g"}}, dirs)
}

func Test_mounts(t *testing.T) {
	// Act
	mounts := mounts()

	// Assert
	assert.Equal(t, []string{
		"$PWD:/workspace",
		"$TOOL_HOME/tools/opencode/data:$CONTAINER_HOME/.opencode",
		"$TOOL_HOME/tools/opencode/share:$CONTAINER_HOME/.local/share/opencode",
		"$TOOL_HOME/tools/opencode/state:$CONTAINER_HOME/.local/state/opencode",
		"$TOOL_HOME/tools/opencode/cache:$CONTAINER_HOME/.cache/opencode",
		"$TOOL_HOME/tools/opencode/config:$CONTAINER_HOME/.config/opencode",
	}, mounts)
}

func TestNew(t *testing.T) {
	t.Run("setup creates the XDG state dirs", func(t *testing.T) {
		// Arrange
		dir := t.TempDir()
		opencode := New("test-checksum")

		// Act
		err := opencode.Setup(dir)

		// Assert
		require.NoError(t, err)
		for _, sub := range []string{"data", "share", "state", "cache", "config"} {
			assert.DirExists(t, filepath.Join(dir, tools.ToolsDirName, "opencode", sub))
		}
	})

	t.Run("reads the latest version as JSON", func(t *testing.T) {
		// Act
		opencode := New("test-checksum")

		// Assert
		assert.Equal(t, tools.LatestVersion{
			Format: tools.VersionJSON,
			Source: "https://opencode.ai/update/api/latest/cli/npm",
		}, opencode.Build.LatestVersion)
	})
}
