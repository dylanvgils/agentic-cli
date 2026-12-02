package secretstore

import (
	"errors"
	"fmt"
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
			name:        "falls back to a file with a warning when no keychain exists",
			opts:        SetOptions{Expires: expires},
			setErr:      fmt.Errorf("%w (%w)", errNoKeychain, errors.New("no secret service")),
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
			value, err := valueIn(t, store, tc.wantBackend, "github")
			require.NoError(t, err)
			assert.Equal(t, []byte("test-secret"), value)
			wantStderr := ""
			if tc.wantWarning {
				wantStderr = "agentic: warning: keychain unavailable (no secret service); storing secret github unencrypted in " + store.file.path("github") + "\n"
			}
			assert.Equal(t, wantStderr, stderr.String())
		})
	}

	t.Run("fails without storing when the keychain refuses", func(t *testing.T) {
		// Arrange
		store, keychain := newTestStore(t)
		keychain.setErr = errors.New("user canceled")

		// Act
		_, err := store.Set("github", []byte("test-secret"), SetOptions{})

		// Assert
		require.EqualError(t, err, "keychain refused secret github (user canceled); retry, or store it in a private file with --file")
		assert.NoFileExists(t, store.file.path("github"))
		entries, err := store.List()
		require.NoError(t, err)
		assert.Empty(t, entries)
	})

	t.Run("keeps its keychain service when the home moves", func(t *testing.T) {
		// Arrange
		store, keychain := newTestStore(t)
		_, err := store.Set("github", []byte("test-secret"), SetOptions{})
		require.NoError(t, err)
		service := keychain.service
		moved := filepath.Join(t.TempDir(), "moved")
		require.NoError(t, os.Rename(filepath.Dir(store.dir), moved))

		// Act
		value, _, err := newStoreOver(moved, keychain).Get("github")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []byte("test-secret"), value)
		assert.Equal(t, service, keychain.service)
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
		assert.Equal(t, "agentic: warning: could not remove the old keychain copy of secret github: keychain locked\n", stderr.String())
	})

	t.Run("refuses an invalid secret", func(t *testing.T) {
		// Arrange
		store, _ := newTestStore(t)

		// Act
		_, err := store.Set("github", []byte(" \n"), SetOptions{})

		// Assert
		require.EqualError(t, err, "secret github is empty")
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

	t.Run("fails when the keychain ID is missing", func(t *testing.T) {
		// Arrange
		store, _ := newTestStore(t)
		_, err := store.Set("github", []byte("test-secret"), SetOptions{})
		require.NoError(t, err)
		idPath := filepath.Join(store.dir, idFile)
		require.NoError(t, os.Remove(idPath))

		// Act
		_, _, err = store.Get("github")

		// Assert
		require.EqualError(t, err, "read secret github from keychain: keychain id "+idPath+" is missing")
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
			_, err = valueIn(t, store, entry.Backend, "github")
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
		github, err := store.Set("github", []byte("test-secret"), SetOptions{})
		require.NoError(t, err)
		aqua, err := store.Set("aqua", []byte("test-secret"), SetOptions{File: true})
		require.NoError(t, err)

		// Act
		entries, err := store.Prune()

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []Entry{aqua, github}, entries)
		assert.Empty(t, keychain.values)
		assert.NoDirExists(t, store.dir)
	})

	t.Run("removes the store with a warning when the index is corrupted", func(t *testing.T) {
		// Arrange
		store, keychain := newTestStore(t)
		_, err := store.Set("github", []byte("test-secret"), SetOptions{})
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(indexPath(store.dir), []byte(`[{"name": "github"`), 0o600))
		stderr := iostreamstest.StubErr(t)

		// Act
		entries, err := store.Prune()

		// Assert
		require.NoError(t, err)
		assert.Empty(t, entries)
		assert.NoDirExists(t, store.dir)
		assert.Equal(t, "agentic: warning: secret index "+indexPath(store.dir)+
			" is unreadable; removing the store - remove its keychain entries of service "+keychain.service+" by hand\n",
			stderr.String())
	})

	t.Run("removes the store with a warning when the keychain ID is missing", func(t *testing.T) {
		// Arrange
		store, keychain := newTestStore(t)
		_, err := store.Set("github", []byte("test-secret"), SetOptions{})
		require.NoError(t, err)
		idPath := filepath.Join(store.dir, idFile)
		require.NoError(t, os.Remove(idPath))
		stderr := iostreamstest.StubErr(t)

		// Act
		_, err = store.Prune()

		// Assert
		require.NoError(t, err)
		assert.NoDirExists(t, store.dir)
		assert.Len(t, keychain.values, 1)
		assert.Equal(t, "agentic: warning: keychain id "+idPath+" is missing; removing the store - remove its keychain entries by hand\n", stderr.String())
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

func TestCheckValue(t *testing.T) {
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
			wantErr: "secret github is empty",
		},
		{
			name:    "refuses a multi-line value",
			value:   []byte("line-one\nline-two"),
			wantErr: "secret github contains line breaks or control characters",
		},
		{
			name:    "refuses an oversized value",
			value:   []byte(strings.Repeat("a", MaxValueSize+1)),
			wantErr: "secret github is larger than 65536 bytes",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got, err := CheckValue("github", tc.value)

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
