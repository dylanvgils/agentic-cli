package migrations

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMoveStateToDataDirs(t *testing.T) {
	// Arrange
	home := t.TempDir()
	toolsDir := filepath.Join(home, "tools")
	copilot := filepath.Join(toolsDir, "copilot")
	pi := filepath.Join(toolsDir, "pi")
	require.NoError(t, os.MkdirAll(copilot, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(copilot, "config.json"), []byte("{}"), 0o640))
	require.NoError(t, os.MkdirAll(filepath.Join(pi, "agent"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(pi, "agent", "auth.json"), []byte("{}"), 0o640))

	// Act
	err := MoveStateToDataDirs(home)

	// Assert
	require.NoError(t, err)
	assertFileContent(t, filepath.Join(copilot, "data", "config.json"), "{}")
	assertFileContent(t, filepath.Join(pi, "data", "auth.json"), "{}")
}

func Test_moveCopilotState(t *testing.T) {
	t.Run("moves the state into data, including an entry named data", func(t *testing.T) {
		// Arrange
		toolsDir := t.TempDir()
		dir := filepath.Join(toolsDir, "copilot")
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "session-state"), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "config.json"), []byte("{}"), 0o640))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "data"), []byte("x"), 0o640))

		// Act
		err := moveCopilotState(toolsDir)

		// Assert
		require.NoError(t, err)
		data := filepath.Join(dir, "data")
		assertFileContent(t, filepath.Join(data, "config.json"), "{}")
		assertFileContent(t, filepath.Join(data, "data"), "x")
		assert.DirExists(t, filepath.Join(data, "session-state"))
		assert.NoDirExists(t, dir+".migrating")
	})

	t.Run("finishes a move that stopped after staging", func(t *testing.T) {
		// Arrange
		toolsDir := t.TempDir()
		dir := filepath.Join(toolsDir, "copilot")
		staging := dir + ".migrating"
		require.NoError(t, os.MkdirAll(staging, 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(staging, "config.json"), []byte("{}"), 0o640))

		// Act
		err := moveCopilotState(toolsDir)

		// Assert
		require.NoError(t, err)
		assertFileContent(t, filepath.Join(dir, "data", "config.json"), "{}")
		assert.NoDirExists(t, staging)
	})

	t.Run("no state does nothing", func(t *testing.T) {
		// Arrange
		toolsDir := t.TempDir()

		// Act
		err := moveCopilotState(toolsDir)

		// Assert
		require.NoError(t, err)
		assert.NoDirExists(t, filepath.Join(toolsDir, "copilot"))
	})
}

func Test_movePiState(t *testing.T) {
	// Arrange
	toolsDir := t.TempDir()
	dir := filepath.Join(toolsDir, "pi")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "agent"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "agent", "auth.json"), []byte("{}"), 0o640))

	// Act
	err := movePiState(toolsDir)

	// Assert
	require.NoError(t, err)
	assertFileContent(t, filepath.Join(dir, "data", "auth.json"), "{}")
	assert.NoDirExists(t, filepath.Join(dir, "agent"))
}
