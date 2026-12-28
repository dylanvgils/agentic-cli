package marketplace

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadRegistry(t *testing.T) {
	t.Run("missing file returns empty registry", func(t *testing.T) {
		// Act
		reg, err := LoadRegistry(t.TempDir())

		// Assert
		require.NoError(t, err)
		assert.Empty(t, reg.Marketplaces)
	})

	t.Run("corrupt file fails naming it", func(t *testing.T) {
		// Arrange
		baseDir := t.TempDir()
		path := filepath.Join(baseDir, registryFileName)
		require.NoError(t, os.WriteFile(path, []byte("{not json"), 0o600))

		// Act
		_, err := LoadRegistry(baseDir)

		// Assert
		require.ErrorContains(t, err, "parse "+path+": ")
	})

	t.Run("unreadable file returns error", func(t *testing.T) {
		// Arrange
		baseDir := t.TempDir()
		require.NoError(t, os.Mkdir(filepath.Join(baseDir, registryFileName), 0o700))

		// Act
		_, err := LoadRegistry(baseDir)

		// Assert
		require.Error(t, err)
	})

	t.Run("round-trips through save", func(t *testing.T) {
		// Arrange
		baseDir := t.TempDir()
		reg := &Registry{Marketplaces: map[string][]RegistryEntry{
			"acme-abcd1234": {{Name: "acme", URL: "git@example.com:acme.git", Projects: []string{"/home/user/proj"}}},
		}}
		require.NoError(t, SaveRegistry(baseDir, reg))

		// Act
		loaded, err := LoadRegistry(baseDir)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, reg.Marketplaces, loaded.Marketplaces)
		info, err := os.Stat(filepath.Join(baseDir, registryFileName))
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o640), info.Mode().Perm())
	})
}

func TestRecordUsage(t *testing.T) {
	t.Run("records and persists who uses each result", func(t *testing.T) {
		// Arrange
		baseDir := t.TempDir()
		results := []Result{
			{Entry: Entry{Name: "acme", URL: "git@example.com:acme.git", ProjectName: "acme"}},
			{Entry: Entry{Name: "beta", URL: "git@example.com:beta.git", ProjectName: "beta"}, Stale: true},
			{Entry: Entry{Name: "team", URL: "git@example.com:team.git", MachineWide: true}},
		}

		// Act
		err := RecordUsage(baseDir, results, "/home/user/proj", "/home/user/.agentic/agentic.json")

		// Assert
		require.NoError(t, err)
		reg, err := LoadRegistry(baseDir)
		require.NoError(t, err)
		acmeKey := CloneDirName("git@example.com:acme.git")
		require.Contains(t, reg.Marketplaces, acmeKey)
		assert.Equal(t, []string{"/home/user/proj"}, reg.Marketplaces[acmeKey][0].Projects)
		betaKey := CloneDirName("git@example.com:beta.git")
		require.Contains(t, reg.Marketplaces, betaKey)
		assert.True(t, reg.Marketplaces[betaKey][0].Stale)
		teamKey := CloneDirName("git@example.com:team.git")
		require.Contains(t, reg.Marketplaces, teamKey)
		assert.Equal(t, []string{"/home/user/.agentic/agentic.json"}, reg.Marketplaces[teamKey][0].Projects)
	})
}

func TestRecordUsage_listedInBoth(t *testing.T) {
	// Arrange
	baseDir := t.TempDir()
	url := "https://git.example.test/acme.git"
	results := []Result{
		{Entry: Entry{Name: "acme", URL: url, MachineWide: true, ProjectName: "other"}},
	}

	// Act
	err := RecordUsage(baseDir, results, "/home/user/proj", "/home/user/.agentic/agentic.json")

	// Assert
	require.NoError(t, err)
	reg, err := LoadRegistry(baseDir)
	require.NoError(t, err)
	assert.Equal(t, []RegistryEntry{
		{Name: "acme", URL: url, Projects: []string{"/home/user/.agentic/agentic.json"}},
		{Name: "other", URL: url, Projects: []string{"/home/user/proj"}},
	}, reg.Marketplaces[CloneDirName(url)])
}

func TestRecordUsage_corruptRegistryFails(t *testing.T) {
	// Arrange
	baseDir := t.TempDir()
	path := filepath.Join(baseDir, registryFileName)
	require.NoError(t, os.WriteFile(path, []byte("{not json"), 0o600))
	results := []Result{{Entry: Entry{Name: "acme", URL: "git@example.com:acme.git"}}}

	// Act
	err := RecordUsage(baseDir, results, "/home/user/proj", "/home/user/.agentic/agentic.json")

	// Assert
	require.ErrorContains(t, err, "parse "+path+": ")
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "{not json", string(data))
}

func TestRegistry_Record(t *testing.T) {
	t.Run("adds a new entry", func(t *testing.T) {
		// Arrange
		reg := &Registry{Marketplaces: map[string][]RegistryEntry{}}

		// Act
		reg.Record("acme-abcd1234", RegistryEntry{Name: "acme", URL: "git@example.com:acme.git"}, "/home/user/projA")

		// Assert
		entries := reg.Marketplaces["acme-abcd1234"]
		require.Len(t, entries, 1)
		assert.Equal(t, "acme", entries[0].Name)
		assert.Equal(t, []string{"/home/user/projA"}, entries[0].Projects)
	})

	t.Run("dedupes project dirs across calls", func(t *testing.T) {
		// Arrange
		reg := &Registry{Marketplaces: map[string][]RegistryEntry{}}
		reg.Record("acme-abcd1234", RegistryEntry{Name: "acme", URL: "git@example.com:acme.git"}, "/home/user/projA")

		// Act
		reg.Record("acme-abcd1234", RegistryEntry{Name: "acme", URL: "git@example.com:acme.git"}, "/home/user/projA")
		reg.Record("acme-abcd1234", RegistryEntry{Name: "acme", URL: "git@example.com:acme.git"}, "/home/user/projB")

		// Assert
		entries := reg.Marketplaces["acme-abcd1234"]
		require.Len(t, entries, 1)
		assert.Equal(t, []string{"/home/user/projA", "/home/user/projB"}, entries[0].Projects)
	})

	t.Run("refreshes Stale on each call", func(t *testing.T) {
		// Arrange
		reg := &Registry{Marketplaces: map[string][]RegistryEntry{}}
		reg.Record("acme-abcd1234", RegistryEntry{
			Name:  "acme",
			URL:   "git@example.com:acme.git",
			Stale: true,
		}, "/home/user/projA")

		// Act
		reg.Record("acme-abcd1234", RegistryEntry{
			Name:  "acme",
			URL:   "git@example.com:acme.git",
			Stale: false,
		}, "/home/user/projA")

		// Assert
		entries := reg.Marketplaces["acme-abcd1234"]
		require.Len(t, entries, 1)
		assert.False(t, entries[0].Stale)
	})

	t.Run("keeps separate entries for different names under the same key", func(t *testing.T) {
		// Arrange
		reg := &Registry{Marketplaces: map[string][]RegistryEntry{}}

		// Act
		reg.Record("acme-abcd1234", RegistryEntry{Name: "foo", URL: "git@example.com:acme.git"}, "/home/user/projA")
		reg.Record("acme-abcd1234", RegistryEntry{Name: "bar", URL: "git@example.com:acme.git"}, "/home/user/projB")

		// Assert
		entries := reg.Marketplaces["acme-abcd1234"]
		require.Len(t, entries, 2)
		assert.Equal(t, "bar", entries[0].Name)
		assert.Equal(t, []string{"/home/user/projB"}, entries[0].Projects)
		assert.Equal(t, "foo", entries[1].Name)
		assert.Equal(t, []string{"/home/user/projA"}, entries[1].Projects)
	})
}
