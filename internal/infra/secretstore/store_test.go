package secretstore

import (
	"errors"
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
		entry, err := store.Set("github", []byte("test-secret"), SetOptions{Expires: expires})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, BackendKeychain, entry.Backend)
		assert.Equal(t, expires, entry.Expires)
		assert.Equal(t, []byte("test-secret"), keychain.values["github"])
		assert.NoFileExists(t, store.file.path("github"))
	})

	t.Run("stores in a file with --file", func(t *testing.T) {
		// Arrange
		store, keychain := newTestStore(t)

		// Act
		entry, err := store.Set("aqua", []byte("test-secret"), SetOptions{File: true})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, BackendFile, entry.Backend)
		assert.Empty(t, keychain.values)
		assert.FileExists(t, store.file.path("aqua"))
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
		assert.Contains(t, stderr.String(), "keychain unavailable (no secret service); storing secret github unencrypted in "+store.file.path("github"))
	})

	t.Run("removes the value an earlier Set left in the other backend", func(t *testing.T) {
		// Arrange
		store, keychain := newTestStore(t)
		_, err := store.Set("github", []byte("old-secret"), SetOptions{})
		require.NoError(t, err)

		// Act
		_, err = store.Set("github", []byte("new-secret"), SetOptions{File: true})

		// Assert
		require.NoError(t, err)
		assert.Empty(t, keychain.values)
	})

	t.Run("warns when the old copy can't be removed", func(t *testing.T) {
		// Arrange
		store, keychain := newTestStore(t)
		_, err := store.Set("github", []byte("old-secret"), SetOptions{})
		require.NoError(t, err)
		keychain.deleteErr = errors.New("keychain locked")
		stderr := iostreamstest.StubErr(t)

		// Act
		entry, err := store.Set("github", []byte("new-secret"), SetOptions{File: true})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, BackendFile, entry.Backend)
		assert.Contains(t, stderr.String(), "could not remove the old keychain copy of secret github: keychain locked")
	})

	t.Run("refuses an invalid secret", func(t *testing.T) {
		// Arrange
		store, _ := newTestStore(t)

		// Act
		_, err := store.Set("github", []byte(" \n"), SetOptions{})

		// Assert
		require.EqualError(t, err, "secret is empty")
	})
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
		assert.NoFileExists(t, store.file.path("aqua"))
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
	// Arrange
	store, _ := newTestStore(t)
	entry, err := store.Set("github", []byte("test-secret"), SetOptions{})
	require.NoError(t, err)

	// Act
	entries, err := store.List()

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []Entry{entry}, entries)
}

func TestCheckName(t *testing.T) {
	for _, tc := range []struct {
		name    string
		secret  string
		wantErr string
	}{
		{
			name:   "accepts lowercase letters, digits, - and _",
			secret: "github_pat-2",
		},
		{
			name:    "refuses uppercase and dots",
			secret:  "GitHub.token",
			wantErr: `invalid secret name "GitHub.token": use up to 63 lowercase letters, digits, - and _, starting with a letter or digit`,
		},
		{
			name:    "refuses a leading dash",
			secret:  "-github",
			wantErr: `invalid secret name "-github": use up to 63 lowercase letters, digits, - and _, starting with a letter or digit`,
		},
		{
			name:    "refuses a name over 63 characters",
			secret:  strings.Repeat("a", 64),
			wantErr: `invalid secret name "` + strings.Repeat("a", 64) + `": use up to 63 lowercase letters, digits, - and _, starting with a letter or digit`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			err := CheckName(tc.secret)

			// Assert
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.EqualError(t, err, tc.wantErr)
		})
	}
}

func Test_checkSecret(t *testing.T) {
	t.Run("refuses an invalid name", func(t *testing.T) {
		// Act
		_, err := checkSecret("GitHub", []byte("test-secret"))

		// Assert
		require.ErrorContains(t, err, `invalid secret name "GitHub"`)
	})

	t.Run("returns the checked value", func(t *testing.T) {
		// Act
		value, err := checkSecret("github", []byte(" test-secret\n"))

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []byte("test-secret"), value)
	})
}

func Test_checkValue(t *testing.T) {
	for _, tc := range []struct {
		name    string
		value   []byte
		want    []byte
		wantErr string
	}{
		{
			name:  "trims surrounding whitespace",
			value: []byte("  test-secret\n"),
			want:  []byte("test-secret"),
		},
		{
			name:    "refuses an empty value",
			value:   []byte(" \n"),
			wantErr: "secret is empty",
		},
		{
			name:    "refuses a multi-line value",
			value:   []byte("line-one\nline-two"),
			wantErr: "secret contains line breaks or control characters",
		},
		{
			name:    "refuses an oversized value",
			value:   []byte(strings.Repeat("a", MaxValueSize+1)),
			wantErr: "secret is larger than 65536 bytes",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got, err := checkValue(tc.value)

			// Assert
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}
