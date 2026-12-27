package agentichome

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_hashStore_save(t *testing.T) {
	// Arrange
	store := newHashStore(t.TempDir(), "store")
	hash := strings.Repeat("a", 64)
	path := store.path(hash)
	require.NoError(t, store.save(hash, []string{"old"}))

	// Act
	err := store.save(hash, []string{"new"})

	// Assert
	require.NoError(t, err)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "[\n  \"new\"\n]", string(data))
}

func Test_hashStore_hashes(t *testing.T) {
	t.Run("returns only files named by a hash, sorted", func(t *testing.T) {
		// Arrange
		store := newHashStore(t.TempDir(), "store")
		first := strings.Repeat("a", 64)
		second := strings.Repeat("b", 64)
		subdir := strings.Repeat("c", 64) + ".json"
		require.NoError(t, os.MkdirAll(filepath.Join(store.dir, subdir), 0o700))
		for _, file := range []string{second + ".json", first + ".json", first + ".txt", "aider.json"} {
			require.NoError(t, os.WriteFile(filepath.Join(store.dir, file), nil, 0o600))
		}

		// Act
		hashes, err := store.hashes()

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{first, second}, hashes)
	})

	t.Run("missing dir has no hashes", func(t *testing.T) {
		// Arrange
		store := newHashStore(t.TempDir(), "store")

		// Act
		hashes, err := store.hashes()

		// Assert
		require.NoError(t, err)
		assert.Empty(t, hashes)
	})
}

func Test_hashStore_remove(t *testing.T) {
	hash := strings.Repeat("a", 64)

	t.Run("deletes the stored file", func(t *testing.T) {
		// Arrange
		store := newHashStore(t.TempDir(), "store")
		require.NoError(t, store.save(hash, "value"))

		// Act
		err := store.remove(hash)

		// Assert
		require.NoError(t, err)
		assert.NoFileExists(t, store.path(hash))
	})

	t.Run("missing file is a no-op", func(t *testing.T) {
		// Arrange
		store := newHashStore(t.TempDir(), "store")

		// Act
		err := store.remove(hash)

		// Assert
		require.NoError(t, err)
	})

	t.Run("malformed hash touches nothing", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		store := newHashStore(home, "store")
		require.NoError(t, os.Mkdir(store.dir, 0o700))
		keep := filepath.Join(home, "agentic.json")
		require.NoError(t, os.WriteFile(keep, []byte("{}"), 0o600))

		// Act
		err := store.remove("../agentic")

		// Assert
		require.NoError(t, err)
		assert.FileExists(t, keep)
	})
}
