package opencode

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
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
	t.Run("keeps the XDG state dirs", func(t *testing.T) {
		// Act
		opencode := New("test-checksum")

		// Assert
		assert.Equal(t, []string{"data", "share", "state", "cache", "config"}, opencode.Runtime.StateDirs)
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
