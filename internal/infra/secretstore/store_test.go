package secretstore

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStore_Set(t *testing.T) {
	t.Run("stores in the keychain", func(t *testing.T) {
		// Arrange
		store, keychain := newTestStore(t)
		expires := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)

		// Act
		entry, err := store.Set("github", []byte("  test-secret\n"), SetOptions{Expires: expires})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, BackendKeychain, entry.Backend)
		assert.Equal(t, expires, entry.Expires)
		assert.Equal(t, []byte("test-secret"), keychain.values["github"])
		assert.NoFileExists(t, store.valuePath("github"))
	})

	t.Run("stores a private file with --file", func(t *testing.T) {
		// Arrange
		store, keychain := newTestStore(t)

		// Act
		entry, err := store.Set("aqua", []byte("test-secret"), SetOptions{File: true})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, BackendFile, entry.Backend)
		assert.Empty(t, keychain.values)
		info, err := os.Stat(store.valuePath("aqua"))
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	})

	t.Run("falls back to a file with a warning when the keychain fails", func(t *testing.T) {
		// Arrange
		store, keychain := newTestStore(t)
		keychain.setErr = errors.New("no secret service")
		stderr := iostreamstest.StubErr(t)

		// Act
		entry, err := store.Set("github", []byte("test-secret"), SetOptions{})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, BackendFile, entry.Backend)
		assert.Contains(t, stderr.String(), "keychain unavailable (no secret service); storing secret github unencrypted in "+store.valuePath("github"))
	})

	t.Run("falls back to a file with a warning without a keychain", func(t *testing.T) {
		// Arrange
		store, keychain := newTestStore(t)
		keychain.unavailable = true
		stderr := iostreamstest.StubErr(t)

		// Act
		entry, err := store.Set("github", []byte("test-secret"), SetOptions{})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, BackendFile, entry.Backend)
		assert.Contains(t, stderr.String(), "no keychain found; storing secret github unencrypted in "+store.valuePath("github"))
	})

	t.Run("replaces an entry and removes its value from the old backend", func(t *testing.T) {
		// Arrange
		store, keychain := newTestStore(t)
		_, err := store.Set("github", []byte("old-secret"), SetOptions{})
		require.NoError(t, err)

		// Act
		_, err = store.Set("github", []byte("new-secret"), SetOptions{File: true})

		// Assert
		require.NoError(t, err)
		assert.Empty(t, keychain.values)
		entries, err := store.List()
		require.NoError(t, err)
		require.Len(t, entries, 1)
		assert.Equal(t, BackendFile, entries[0].Backend)
	})

	for _, tc := range []struct {
		name    string
		secret  string
		value   []byte
		wantErr string
	}{
		{
			name:    "refuses an invalid name",
			secret:  "GitHub.token",
			value:   []byte("test-secret"),
			wantErr: `invalid secret name "GitHub.token": use up to 63 lowercase letters, digits, - and _, starting with a letter or digit`,
		},
		{
			name:    "refuses an empty value",
			secret:  "github",
			value:   []byte(" \n"),
			wantErr: "secret is empty",
		},
		{
			name:    "refuses a multi-line value",
			secret:  "github",
			value:   []byte("line-one\nline-two"),
			wantErr: "secret contains line breaks or control characters",
		},
		{
			name:    "refuses an oversized value",
			secret:  "github",
			value:   []byte(strings.Repeat("a", MaxValueSize+1)),
			wantErr: "secret is larger than 65536 bytes",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			store, _ := newTestStore(t)

			// Act
			_, err := store.Set(tc.secret, tc.value, SetOptions{})

			// Assert
			require.EqualError(t, err, tc.wantErr)
		})
	}
}

func TestStore_Get(t *testing.T) {
	t.Run("returns the value from its backend", func(t *testing.T) {
		// Arrange
		store, _ := newTestStore(t)
		_, err := store.Set("github", []byte("keychain-secret"), SetOptions{})
		require.NoError(t, err)
		_, err = store.Set("aqua", []byte("file-secret"), SetOptions{File: true})
		require.NoError(t, err)

		// Act
		fromKeychain, _, keychainErr := store.Get("github")
		fromFile, entry, fileErr := store.Get("aqua")

		// Assert
		require.NoError(t, keychainErr)
		require.NoError(t, fileErr)
		assert.Equal(t, []byte("keychain-secret"), fromKeychain)
		assert.Equal(t, []byte("file-secret"), fromFile)
		assert.Equal(t, "aqua", entry.Name)
	})

	t.Run("drops a line break the keychain helper added", func(t *testing.T) {
		// Arrange
		store, keychain := newTestStore(t)
		_, err := store.Set("github", []byte("test-secret"), SetOptions{})
		require.NoError(t, err)
		keychain.values["github"] = []byte("test-secret\n")

		// Act
		value, _, err := store.Get("github")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []byte("test-secret"), value)
	})

	t.Run("refuses an unknown name with a hint", func(t *testing.T) {
		// Arrange
		store, _ := newTestStore(t)

		// Act
		_, _, err := store.Get("github")

		// Assert
		require.ErrorIs(t, err, ErrNotFound)
		require.EqualError(t, err, "secret not found: github; add it with: agentic secret set github")
	})

	t.Run("wraps a backend error", func(t *testing.T) {
		// Arrange
		store, keychain := newTestStore(t)
		_, err := store.Set("github", []byte("test-secret"), SetOptions{})
		require.NoError(t, err)
		delete(keychain.values, "github")

		// Act
		_, _, err = store.Get("github")

		// Assert
		require.EqualError(t, err, "read secret github from keychain: not in the keychain")
	})
}

func TestStore_Lookup(t *testing.T) {
	// Arrange
	store, _ := newTestStore(t)
	_, err := store.Set("github", []byte("test-secret"), SetOptions{})
	require.NoError(t, err)

	// Act
	entry, found, err := store.Lookup("github")
	_, missing, missingErr := store.Lookup("aqua")

	// Assert
	require.NoError(t, err)
	require.NoError(t, missingErr)
	assert.True(t, found)
	assert.Equal(t, "github", entry.Name)
	assert.False(t, missing)
}

func TestStore_Remove(t *testing.T) {
	t.Run("removes the value and entry", func(t *testing.T) {
		// Arrange
		store, keychain := newTestStore(t)
		_, err := store.Set("github", []byte("test-secret"), SetOptions{})
		require.NoError(t, err)
		_, err = store.Set("aqua", []byte("test-secret"), SetOptions{File: true})
		require.NoError(t, err)

		// Act
		keychainErr := store.Remove("github")
		fileErr := store.Remove("aqua")

		// Assert
		require.NoError(t, keychainErr)
		require.NoError(t, fileErr)
		assert.Empty(t, keychain.values)
		assert.NoFileExists(t, store.valuePath("aqua"))
		entries, err := store.List()
		require.NoError(t, err)
		assert.Empty(t, entries)
	})

	t.Run("refuses an unknown name", func(t *testing.T) {
		// Arrange
		store, _ := newTestStore(t)

		// Act
		err := store.Remove("github")

		// Assert
		require.ErrorIs(t, err, ErrNotFound)
	})
}

func TestStore_List(t *testing.T) {
	t.Run("sorts by name", func(t *testing.T) {
		// Arrange
		store, _ := newTestStore(t)
		for _, name := range []string{"zeta", "alpha"} {
			_, err := store.Set(name, []byte("test-secret"), SetOptions{})
			require.NoError(t, err)
		}

		// Act
		entries, err := store.List()

		// Assert
		require.NoError(t, err)
		require.Len(t, entries, 2)
		assert.Equal(t, "alpha", entries[0].Name)
		assert.Equal(t, "zeta", entries[1].Name)
	})

	t.Run("refuses a corrupt index", func(t *testing.T) {
		// Arrange
		store, _ := newTestStore(t)
		require.NoError(t, os.MkdirAll(store.dir, 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(store.dir, indexFile), []byte("{"), 0o600))

		// Act
		_, err := store.List()

		// Assert
		require.ErrorContains(t, err, "parse secret index")
	})
}
