package run

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_setupToolState(t *testing.T) {
	spec := tools.Tool{
		Name: "example",
		Runtime: tools.Runtime{
			StateDirs: []string{"data", "nested/dir"},
			StateFiles: []tools.StateFile{
				{Path: "example.json", Content: "{}"},
				{Path: "data/settings.json", Content: `{"test":true}`},
			},
		},
	}

	t.Run("creates the state dirs and files", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		stateDir := filepath.Join(home, tools.ToolsDirName, "example")

		// Act
		err := setupToolState(spec, home)

		// Assert
		require.NoError(t, err)
		assert.DirExists(t, filepath.Join(stateDir, "nested", "dir"))
		got, err := os.ReadFile(filepath.Join(stateDir, "data", "settings.json"))
		require.NoError(t, err)
		assert.JSONEq(t, `{"test":true}`, string(got))
	})

	t.Run("keeps existing files", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		path := filepath.Join(home, tools.ToolsDirName, "example", "example.json")
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(`{"existing":true}`), 0o600))

		// Act
		err := setupToolState(spec, home)

		// Assert
		require.NoError(t, err)
		got, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.JSONEq(t, `{"existing":true}`, string(got))
	})

	t.Run("a tool without state gets its state dir", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		bare := tools.Tool{Name: "example"}

		// Act
		err := setupToolState(bare, home)

		// Assert
		require.NoError(t, err)
		assert.DirExists(t, filepath.Join(home, tools.ToolsDirName, "example"))
	})

	t.Run("returns the error when the state dir can't be created", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		blocker := filepath.Join(home, tools.ToolsDirName)
		require.NoError(t, os.WriteFile(blocker, nil, 0o600))

		// Act
		err := setupToolState(spec, home)

		// Assert
		require.Error(t, err)
	})
}
