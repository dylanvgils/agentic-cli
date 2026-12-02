package secretstore

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFileBackend_Set(t *testing.T) {
	// Arrange
	file := fileBackend{dir: filepath.Join(t.TempDir(), storeDir)}

	// Act
	err := file.Set("github", []byte("test-secret"))

	// Assert
	require.NoError(t, err)
	info, err := os.Stat(file.path("github"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	value, err := file.Get("github")
	require.NoError(t, err)
	assert.Equal(t, []byte("test-secret"), value)
}

func TestFileBackend_Delete(t *testing.T) {
	file := fileBackend{dir: t.TempDir()}

	t.Run("removes the file", func(t *testing.T) {
		// Arrange
		require.NoError(t, file.Set("github", []byte("test-secret")))

		// Act
		err := file.Delete("github")

		// Assert
		require.NoError(t, err)
		assert.NoFileExists(t, file.path("github"))
	})

	t.Run("succeeds for a missing file", func(t *testing.T) {
		// Act
		err := file.Delete("missing")

		// Assert
		require.NoError(t, err)
	})
}
