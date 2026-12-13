package migrations

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMoveCopilotState(t *testing.T) {
	t.Run("moves the state into data, including an entry named data", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		dir := filepath.Join(home, "tools", "copilot")
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "session-state"), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "config.json"), []byte("{}"), 0o640))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "data"), []byte("x"), 0o640))

		// Act
		err := MoveCopilotState(home)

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
		home := t.TempDir()
		dir := filepath.Join(home, "tools", "copilot")
		staging := dir + ".migrating"
		require.NoError(t, os.MkdirAll(staging, 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(staging, "config.json"), []byte("{}"), 0o640))

		// Act
		err := MoveCopilotState(home)

		// Assert
		require.NoError(t, err)
		assertFileContent(t, filepath.Join(dir, "data", "config.json"), "{}")
		assert.NoDirExists(t, staging)
	})

	t.Run("no copilot state does nothing", func(t *testing.T) {
		// Arrange
		home := t.TempDir()

		// Act
		err := MoveCopilotState(home)

		// Assert
		require.NoError(t, err)
		assert.NoDirExists(t, filepath.Join(home, "tools", "copilot"))
	})
}
