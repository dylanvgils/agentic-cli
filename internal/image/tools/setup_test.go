package tools

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTool_Setup(t *testing.T) {
	spec := Tool{
		Name: "example",
		Runtime: Runtime{
			StateDirs: []string{"data", "nested/dir"},
			StateFiles: []StateFile{
				{Path: "example.json", Content: "{}"},
				{Path: "data/settings.json", Content: `{"test":true}`},
			},
		},
	}

	t.Run("creates the state dirs and files", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		stateDir := filepath.Join(home, ToolsDirName, "example")

		// Act
		err := spec.Setup(home)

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
		path := filepath.Join(home, ToolsDirName, "example", "example.json")
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(`{"existing":true}`), 0o600))

		// Act
		err := spec.Setup(home)

		// Assert
		require.NoError(t, err)
		got, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.JSONEq(t, `{"existing":true}`, string(got))
	})

	t.Run("a tool without state gets its state dir", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		bare := Tool{Name: "example"}

		// Act
		err := bare.Setup(home)

		// Assert
		require.NoError(t, err)
		assert.DirExists(t, filepath.Join(home, ToolsDirName, "example"))
	})

	t.Run("returns the error when the state dir can't be created", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		blocker := filepath.Join(home, ToolsDirName)
		require.NoError(t, os.WriteFile(blocker, nil, 0o600))

		// Act
		err := spec.Setup(home)

		// Assert
		require.Error(t, err)
	})
}
