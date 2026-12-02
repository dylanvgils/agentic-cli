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
	expires := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)

	for _, tc := range []struct {
		name        string
		opts        SetOptions
		setErr      error
		wantBackend Backend
		wantWarning bool
	}{
		{
			name:        "stores in the keychain",
			opts:        SetOptions{Expires: expires},
			wantBackend: BackendKeychain,
		},
		{
			name:        "stores in a file with --file",
			opts:        SetOptions{File: true, Expires: expires},
			wantBackend: BackendFile,
		},
		{
			name:        "falls back to a file with a warning when the keychain fails",
			opts:        SetOptions{Expires: expires},
			setErr:      errors.New("no secret service"),
			wantBackend: BackendFile,
			wantWarning: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			store, keychain := newTestStore(t)
			keychain.setErr = tc.setErr
			stderr := iostreamstest.StubErr(t)

			// Act
			entry, err := store.Set("github", []byte("test-secret"), tc.opts)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.wantBackend, entry.Backend)
			assert.Equal(t, expires, entry.Expires)
			value, err := store.backendFor(tc.wantBackend).Get("github")
			require.NoError(t, err)
			assert.Equal(t, []byte("test-secret"), value)
			wantStderr := ""
			if tc.wantWarning {
				wantStderr = "agentic: warning: keychain unavailable (no secret service); storing secret github unencrypted in " + store.file.path("github") + "\n"
			}
			assert.Equal(t, wantStderr, stderr.String())
		})
	}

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
		assert.Equal(t, "agentic: warning: could not remove the old keychain copy of secret github: keychain locked\n", stderr.String())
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
	for _, tc := range []struct {
		name string
		opts SetOptions
	}{
		{
			name: "returns the value from the keychain",
			opts: SetOptions{},
		},
		{
			name: "returns the value from a file",
			opts: SetOptions{File: true},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			store, _ := newTestStore(t)
			stored, err := store.Set("github", []byte("test-secret"), tc.opts)
			require.NoError(t, err)

			// Act
			value, entry, err := store.Get("github")

			// Assert
			require.NoError(t, err)
			assert.Equal(t, []byte("test-secret"), value)
			assert.Equal(t, stored, entry)
		})
	}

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
	for _, tc := range []struct {
		name      string
		secret    string
		wantFound bool
	}{
		{
			name:      "finds a stored secret",
			secret:    "github",
			wantFound: true,
		},
		{
			name:   "reports a missing one",
			secret: "aqua",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			store, _ := newTestStore(t)
			_, err := store.Set("github", []byte("test-secret"), SetOptions{})
			require.NoError(t, err)

			// Act
			entry, found, err := store.Lookup(tc.secret)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.wantFound, found)
			assert.Equal(t, tc.wantFound, entry.Name == tc.secret)
		})
	}
}

func TestStore_Remove(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts SetOptions
	}{
		{
			name: "removes the value from the keychain and the entry",
			opts: SetOptions{},
		},
		{
			name: "removes the value from a file and the entry",
			opts: SetOptions{File: true},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			store, _ := newTestStore(t)
			entry, err := store.Set("github", []byte("test-secret"), tc.opts)
			require.NoError(t, err)

			// Act
			err = store.Remove("github")

			// Assert
			require.NoError(t, err)
			_, err = store.backendFor(entry.Backend).Get("github")
			require.Error(t, err)
			entries, err := store.List()
			require.NoError(t, err)
			assert.Empty(t, entries)
		})
	}

	t.Run("refuses an unknown name", func(t *testing.T) {
		// Arrange
		store, _ := newTestStore(t)

		// Act
		err := store.Remove("github")

		// Assert
		require.ErrorIs(t, err, ErrNotFound)
	})
}

func TestStore_Prune(t *testing.T) {
	t.Run("removes every secret and the store dir", func(t *testing.T) {
		// Arrange
		store, keychain := newTestStore(t)
		_, err := store.Set("github", []byte("test-secret"), SetOptions{})
		require.NoError(t, err)
		_, err = store.Set("aqua", []byte("test-secret"), SetOptions{File: true})
		require.NoError(t, err)

		// Act
		names, err := store.Prune()

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"aqua", "github"}, names)
		assert.Empty(t, keychain.values)
		assert.NoDirExists(t, store.dir)
	})

	t.Run("salvages names from a corrupted index and removes stray files", func(t *testing.T) {
		// Arrange
		store, keychain := newTestStore(t)
		_, err := store.Set("github", []byte("test-secret"), SetOptions{})
		require.NoError(t, err)
		require.NoError(t, store.file.Set("aqua", []byte("test-secret")))
		require.NoError(t, os.WriteFile(indexPath(store.dir), []byte(`[{"name": "github", "backend": "keych`), 0o600))
		stderr := iostreamstest.StubErr(t)

		// Act
		names, err := store.Prune()

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"aqua", "github"}, names)
		assert.Empty(t, keychain.values)
		assert.NoDirExists(t, store.dir)
		assert.Equal(t, "agentic: warning: parse secret index "+indexPath(store.dir)+
			": unexpected end of JSON input; removing the secrets it still names - remove other keychain entries of service agentic by hand\n",
			stderr.String())
	})

	t.Run("returns nothing for an empty store", func(t *testing.T) {
		// Arrange
		store, _ := newTestStore(t)

		// Act
		names, err := store.Prune()

		// Assert
		require.NoError(t, err)
		assert.Empty(t, names)
	})

	for _, tc := range []struct {
		name     string
		opts     SetOptions
		wantErr  string
		wantKept bool
	}{
		{
			name:     "fails and keeps the store when the keychain holding a secret fails",
			opts:     SetOptions{},
			wantErr:  "remove secret github from keychain: locked",
			wantKept: true,
		},
		{
			name: "ignores a keychain failure for a file secret",
			opts: SetOptions{File: true},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			store, keychain := newTestStore(t)
			_, err := store.Set("github", []byte("test-secret"), tc.opts)
			require.NoError(t, err)
			keychain.deleteErr = errors.New("locked")

			// Act
			_, err = store.Prune()

			// Assert
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
			}
			entries, err := store.List()
			require.NoError(t, err)
			assert.Equal(t, tc.wantKept, len(entries) == 1)
		})
	}

	t.Run("warns on a keychain failure for a salvaged name", func(t *testing.T) {
		// Arrange
		store, keychain := newTestStore(t)
		require.NoError(t, os.MkdirAll(store.dir, 0o700))
		require.NoError(t, os.WriteFile(indexPath(store.dir), []byte(`{"name": "github"`), 0o600))
		keychain.deleteErr = errors.New("locked")
		stderr := iostreamstest.StubErr(t)

		// Act
		names, err := store.Prune()

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"github"}, names)
		assert.Contains(t, stderr.String(), "agentic: warning: could not remove secret github from the keychain, if it is there: locked\n")
	})

	t.Run("skips an invalid name in the index", func(t *testing.T) {
		// Arrange
		store, _ := newTestStore(t)
		outside := filepath.Join(filepath.Dir(store.dir), "outside")
		require.NoError(t, os.WriteFile(outside, []byte("keep"), 0o600))
		require.NoError(t, os.MkdirAll(store.dir, 0o700))
		require.NoError(t, os.WriteFile(indexPath(store.dir), []byte(`[{"name": "../outside", "backend": "file"}]`), 0o600))
		stderr := iostreamstest.StubErr(t)

		// Act
		names, err := store.Prune()

		// Assert
		require.NoError(t, err)
		assert.Empty(t, names)
		assert.FileExists(t, outside)
		assert.Contains(t, stderr.String(), `agentic: warning: skipping index entry: invalid secret name "../outside"`)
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
	for _, tc := range []struct {
		name    string
		secret  string
		value   []byte
		want    []byte
		wantErr string
	}{
		{
			name:    "refuses an invalid name",
			secret:  "GitHub",
			value:   []byte("test-secret"),
			wantErr: `invalid secret name "GitHub": use up to 63 lowercase letters, digits, - and _, starting with a letter or digit`,
		},
		{
			name:   "returns the checked value",
			secret: "github",
			value:  []byte(" test-secret\n"),
			want:   []byte("test-secret"),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got, err := checkSecret(tc.secret, tc.value)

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
