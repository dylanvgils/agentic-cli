package copilot

import (
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/tool"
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

func Test_setup(t *testing.T) {
	// Arrange
	dir := t.TempDir()

	// Act
	err := setup(dir)

	// Assert
	require.NoError(t, err)
	assert.DirExists(t, filepath.Join(dir, tool.ToolsDirName, "copilot"))
}
