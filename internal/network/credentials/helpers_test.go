package credentials

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/infra/secretstore"
	"github.com/stretchr/testify/require"
)

// expiredKey names the secret a fakeStore reports as expired since 2020-01-01.
const expiredKey = "_expired"

// fakeStore is an in-memory Store of name to value.
type fakeStore map[string]string

func (s fakeStore) Get(name string) ([]byte, secretstore.Entry, error) {
	value, ok := s[name]
	if !ok {
		return nil, secretstore.Entry{}, fmt.Errorf("%w: %s", secretstore.ErrNotFound, name)
	}
	entry := secretstore.Entry{Name: name}
	if s[expiredKey] == name {
		entry.Expires = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	return []byte(value), entry, nil
}

// writeSecret writes content to a temp file and returns its path.
func writeSecret(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "secret")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

// stubHome points the user's home directory at a temp dir and returns it.
func stubHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return home
}

// stubPresets replaces the preset table with dummy presets for the test.
func stubPresets(t *testing.T, stub map[string]preset) {
	t.Helper()
	original := presets
	presets = stub
	t.Cleanup(func() { presets = original })
}
