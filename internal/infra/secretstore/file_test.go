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
	data, err := os.ReadFile(file.path("github"))
	require.NoError(t, err)
	assert.Equal(t, []byte("test-secret"), data)
}

func TestFileBackend_Get(t *testing.T) {
	// Arrange
	file := fileBackend{dir: t.TempDir()}
	require.NoError(t, os.WriteFile(file.path("github"), []byte("test-secret"), 0o600))

	// Act
	value, err := file.Get("github")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []byte("test-secret"), value)
}

func TestFileBackend_Delete(t *testing.T) {
	for _, tc := range []struct {
		name   string
		exists bool
	}{
		{
			name:   "removes the file",
			exists: true,
		},
		{
			name: "succeeds for a missing file",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			file := fileBackend{dir: t.TempDir()}
			if tc.exists {
				require.NoError(t, os.WriteFile(file.path("github"), []byte("test-secret"), 0o600))
			}

			// Act
			err := file.Delete("github")

			// Assert
			require.NoError(t, err)
			assert.NoFileExists(t, file.path("github"))
		})
	}
}
