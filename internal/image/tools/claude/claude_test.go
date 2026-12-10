package claude

import (
	"os"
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
	assert.Equal(t, []sandbox.EphemeralDir{{Path: "/tmp", Size: "1g"}}, dirs)
}

func Test_mounts(t *testing.T) {
	// Act
	mounts := mounts()

	// Assert
	assert.Equal(t, []string{
		"$PWD:/workspace",
		"$TOOL_HOME/tools/claude/data:$CONTAINER_HOME/.claude",
		"$TOOL_HOME/tools/claude/.claude.json:$CONTAINER_HOME/.claude.json",
	}, mounts)
}

func Test_setup(t *testing.T) {
	t.Run("creates data dir and default JSON", func(t *testing.T) {
		// Arrange
		dir := t.TempDir()

		// Act
		err := setup(dir)

		// Assert
		require.NoError(t, err)
		assert.DirExists(t, filepath.Join(dir, tool.ToolsDirName, "claude", "data"))
		got, err := os.ReadFile(filepath.Join(dir, tool.ToolsDirName, "claude", ".claude.json"))
		require.NoError(t, err)
		assert.Equal(t, "{}", string(got))
	})

	t.Run("does not overwrite existing JSON", func(t *testing.T) {
		// Arrange
		dir := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(dir, tool.ToolsDirName, "claude"), 0o750))
		p := filepath.Join(dir, tool.ToolsDirName, "claude", ".claude.json")
		require.NoError(t, os.WriteFile(p, []byte(`{"existing":true}`), 0o640))

		// Act
		err := setup(dir)

		// Assert
		require.NoError(t, err)
		got, err := os.ReadFile(p)
		require.NoError(t, err)
		assert.Equal(t, `{"existing":true}`, string(got))
	})
}
