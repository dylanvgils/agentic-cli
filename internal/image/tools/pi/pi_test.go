package pi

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
	assert.Equal(t, []sandbox.EphemeralDir{
		{Path: "/tmp", Size: "1g"},
		{Path: "$CONTAINER_HOME/.npm", Size: "1g"},
	}, dirs)
}

func Test_mounts(t *testing.T) {
	// Act
	mounts := mounts()

	// Assert
	assert.Equal(t, []string{
		"$PWD:/workspace",
		"$TOOL_HOME/tools/pi/agent:$CONTAINER_HOME/.pi/agent",
	}, mounts)
}

func TestNew(t *testing.T) {
	t.Run("keeps an agent dir", func(t *testing.T) {
		// Act
		pi := New("test-checksum")

		// Assert
		assert.Equal(t, []string{"agent"}, pi.Runtime.StateDirs)
	})

	t.Run("reads the latest version as JSON", func(t *testing.T) {
		// Act
		pi := New("test-checksum")

		// Assert
		assert.Equal(t, tools.LatestVersion{
			Format: tools.VersionJSON,
			Source: "https://pi.dev/api/installer/releases/latest",
		}, pi.Build.LatestVersion)
	})
}
