package agentichome

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCustomInstallsHash(t *testing.T) {
	helm := agenticrc.CustomInstall{Name: "helm", Run: []string{"echo helm"}}

	t.Run("no installs has no hash", func(t *testing.T) {
		// Act
		hash := CustomInstallsHash(nil)

		// Assert
		assert.Empty(t, hash)
	})

	t.Run("same installs hash the same", func(t *testing.T) {
		// Act
		first := CustomInstallsHash([]agenticrc.CustomInstall{helm})
		second := CustomInstallsHash([]agenticrc.CustomInstall{{Name: "helm", Run: []string{"echo helm"}}})

		// Assert
		assert.Len(t, first, 64)
		assert.Equal(t, first, second)
	})

	t.Run("changed run commands change the hash", func(t *testing.T) {
		// Act
		before := CustomInstallsHash([]agenticrc.CustomInstall{helm})
		after := CustomInstallsHash([]agenticrc.CustomInstall{{Name: "helm", Run: []string{"echo other"}}})

		// Assert
		assert.NotEqual(t, before, after)
	})
}

func TestSaveCustomInstalls(t *testing.T) {
	t.Run("writes installs under their hash", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		installs := []agenticrc.CustomInstall{{Name: "helm", Run: []string{"echo helm"}}}

		// Act
		err := SaveCustomInstalls(home, installs)

		// Assert
		require.NoError(t, err)
		assert.FileExists(t, filepath.Join(home, CustomInstallsDirName, CustomInstallsHash(installs)+".json"))
	})

	for _, tc := range []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "a valid file is left alone",
			content: `[{"name":"helm","run":["echo helm"]}]`,
			want:    `[{"name":"helm","run":["echo helm"]}]`,
		},
		{
			name:    "a broken file is replaced",
			content: `[{"name":`,
			want:    "[\n  {\n    \"name\": \"helm\",\n    \"run\": [\n      \"echo helm\"\n    ]\n  }\n]",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			home := t.TempDir()
			installs := []agenticrc.CustomInstall{{Name: "helm", Run: []string{"echo helm"}}}
			path := filepath.Join(home, CustomInstallsDirName, CustomInstallsHash(installs)+".json")
			require.NoError(t, os.Mkdir(filepath.Dir(path), 0o750))
			require.NoError(t, os.WriteFile(path, []byte(tc.content), 0o600))

			// Act
			err := SaveCustomInstalls(home, installs)

			// Assert
			require.NoError(t, err)
			stored, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, tc.want, string(stored))
		})
	}

	t.Run("no installs writes nothing", func(t *testing.T) {
		// Arrange
		home := t.TempDir()

		// Act
		err := SaveCustomInstalls(home, nil)

		// Assert
		require.NoError(t, err)
		assert.NoDirExists(t, filepath.Join(home, CustomInstallsDirName))
	})
}

func TestStoredCustomInstalls(t *testing.T) {
	// Arrange
	home := t.TempDir()
	installs := []agenticrc.CustomInstall{{Name: "helm", Run: []string{"echo helm"}}}
	require.NoError(t, SaveCustomInstalls(home, installs))

	// Act
	hashes, err := StoredCustomInstalls(home)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []string{CustomInstallsHash(installs)}, hashes)
}

func TestLoadCustomInstalls(t *testing.T) {
	installs := []agenticrc.CustomInstall{{Name: "helm", Run: []string{"echo helm"}}}
	hash := CustomInstallsHash(installs)

	t.Run("round-trips saved installs", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		require.NoError(t, SaveCustomInstalls(home, installs))

		// Act
		loaded, ok := LoadCustomInstalls(home, hash)

		// Assert
		assert.True(t, ok)
		assert.Equal(t, installs, loaded)
	})

	t.Run("missing file is not ok", func(t *testing.T) {
		// Act
		_, ok := LoadCustomInstalls(t.TempDir(), hash)

		// Assert
		assert.False(t, ok)
	})

	t.Run("malformed hash is not read", func(t *testing.T) {
		// Act
		_, ok := LoadCustomInstalls(t.TempDir(), "../agentic")

		// Assert
		assert.False(t, ok)
	})

	t.Run("content not matching its hash is not ok", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		require.NoError(t, SaveCustomInstalls(home, installs))
		path := filepath.Join(home, CustomInstallsDirName, hash+".json")
		require.NoError(t, os.WriteFile(path, []byte(`[{"name":"helm","run":["echo edited"]}]`), 0o640))

		// Act
		_, ok := LoadCustomInstalls(home, hash)

		// Assert
		assert.False(t, ok)
	})
}

func TestRemoveCustomInstalls(t *testing.T) {
	// Arrange
	home := t.TempDir()
	installs := []agenticrc.CustomInstall{{Name: "helm", Run: []string{"echo helm"}}}
	hash := CustomInstallsHash(installs)
	require.NoError(t, SaveCustomInstalls(home, installs))

	// Act
	err := RemoveCustomInstalls(home, hash)

	// Assert
	require.NoError(t, err)
	assert.NoFileExists(t, filepath.Join(home, CustomInstallsDirName, hash+".json"))
}
