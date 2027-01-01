package marketplace

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_liveProjects(t *testing.T) {
	dirName := CloneDirName("git@example.com:acme.git")

	for _, tc := range []struct {
		name     string
		rcName   string
		rcURL    string
		missing  bool
		wantLive bool
	}{
		{
			name:     "keeps projects that still declare a matching marketplace",
			rcName:   "acme",
			rcURL:    "git@example.com:acme.git",
			wantLive: true,
		},
		{name: "drops projects whose config no longer references it", rcName: "acme", rcURL: "git@example.com:different.git"},
		{
			name:   "drops projects that kept the URL but renamed the marketplace's name key",
			rcName: "renamed",
			rcURL:  "git@example.com:acme.git",
		},
		{name: "drops projects whose directory no longer exists", missing: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			proj := filepath.Join(t.TempDir(), "gone")
			if !tc.missing {
				proj = t.TempDir()
				writeMarketplaceRC(t, proj, tc.rcName, tc.rcURL)
			}

			// Act
			live, _ := liveProjects(dirName, "acme", []string{proj}, MachineWide{})

			// Assert
			if tc.wantLive {
				assert.Equal(t, []string{proj}, live)
			} else {
				assert.Empty(t, live)
			}
		})
	}
}

func Test_liveProjects_machineWide(t *testing.T) {
	dirName := CloneDirName("git@example.com:acme.git")
	configFile := filepath.Join(t.TempDir(), "agentic.json")

	for _, tc := range []struct {
		name         string
		marketplaces []agenticrc.Marketplace
		projects     []string
		want         []string
	}{
		{
			name: "agentic.json lists it",
			marketplaces: []agenticrc.Marketplace{{
				Name: "acme",
				URL:  "git@example.com:acme.git",
			}},
			projects: []string{configFile},
			want:     []string{configFile},
		},
		{
			name: "agentic.json lists it but no run recorded that yet",
			marketplaces: []agenticrc.Marketplace{{
				Name: "acme",
				URL:  "git@example.com:acme.git",
			}},
			want: []string{configFile},
		},
		{
			name:     "agentic.json no longer lists it",
			projects: []string{configFile},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			machine := MachineWide{
				ConfigFile:   configFile,
				Marketplaces: tc.marketplaces,
			}

			// Act
			live, _ := liveProjects(dirName, "acme", tc.projects, machine)

			// Assert
			assert.Equal(t, tc.want, live)
		})
	}
}

func TestPrune(t *testing.T) {
	t.Run("keeps a clone still referenced by a live project", func(t *testing.T) {
		// Arrange
		baseDir := t.TempDir()
		proj := t.TempDir()
		writeMarketplaceRC(t, proj, "acme", "git@example.com:acme.git")
		dirName := makeClone(t, baseDir)
		reg := &Registry{Marketplaces: map[string][]RegistryEntry{
			dirName: {{Name: "acme", URL: "git@example.com:acme.git", Projects: []string{proj}}},
		}}

		// Act
		updated, report, err := Prune(baseDir, reg, MachineWide{})

		// Assert
		require.NoError(t, err)
		assert.DirExists(t, filepath.Join(baseDir, dirName))
		require.Len(t, report, 1)
		assert.Equal(t, PruneResult{Kind: PruneKept, DirName: dirName, Name: "acme", Projects: []string{proj}}, report[0])
		require.Len(t, updated.Marketplaces[dirName], 1)
		assert.Equal(t, []string{proj}, updated.Marketplaces[dirName][0].Projects)
	})

	t.Run("keeps a clone of a project whose config doesn't load", func(t *testing.T) {
		// Arrange
		baseDir := t.TempDir()
		proj := t.TempDir()
		require.NoError(t, os.WriteFile(agenticrc.RCPath(proj), []byte("unknown = true\n"), 0o644))
		dirName := makeClone(t, baseDir)
		reg := &Registry{Marketplaces: map[string][]RegistryEntry{
			dirName: {{Name: "acme", URL: "git@example.com:acme.git", Projects: []string{proj}}},
		}}

		// Act
		updated, _, err := Prune(baseDir, reg, MachineWide{})

		// Assert
		require.NoError(t, err)
		assert.DirExists(t, filepath.Join(baseDir, dirName))
		assert.Equal(t, reg.Marketplaces, updated.Marketplaces)
	})

	t.Run("removes a clone of a deleted project under a config that doesn't load", func(t *testing.T) {
		// Arrange
		baseDir := t.TempDir()
		parent := t.TempDir()
		proj := filepath.Join(parent, "gone")
		require.NoError(t, os.WriteFile(agenticrc.RCPath(parent), []byte("unknown = true\n"), 0o644))
		dirName := makeClone(t, baseDir)
		reg := &Registry{Marketplaces: map[string][]RegistryEntry{
			dirName: {{Name: "acme", URL: "git@example.com:acme.git", Projects: []string{proj}}},
		}}

		// Act
		updated, report, err := Prune(baseDir, reg, MachineWide{})

		// Assert
		require.NoError(t, err)
		assert.NoDirExists(t, filepath.Join(baseDir, dirName))
		assert.Equal(t, []PruneResult{{Kind: PruneRemoved, DirName: dirName, Name: "acme"}}, report)
		assert.Empty(t, updated.Marketplaces)
	})

	t.Run("removes a clone no project references anymore", func(t *testing.T) {
		// Arrange
		baseDir := t.TempDir()
		proj := t.TempDir() // exists but no longer declares this marketplace
		dirName := makeClone(t, baseDir)
		reg := &Registry{Marketplaces: map[string][]RegistryEntry{
			dirName: {{Name: "acme", URL: "git@example.com:acme.git", Projects: []string{proj}}},
		}}

		// Act
		updated, report, err := Prune(baseDir, reg, MachineWide{})

		// Assert
		require.NoError(t, err)
		assert.NoDirExists(t, filepath.Join(baseDir, dirName))
		require.Len(t, report, 1)
		assert.Equal(t, PruneResult{Kind: PruneRemoved, DirName: dirName, Name: "acme"}, report[0])
		assert.NotContains(t, updated.Marketplaces, dirName)
	})

	t.Run("skips a clone with no usage record", func(t *testing.T) {
		// Arrange
		baseDir := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(baseDir, "untracked-clone"), 0o755))
		reg := &Registry{Marketplaces: map[string][]RegistryEntry{}}

		// Act
		updated, report, err := Prune(baseDir, reg, MachineWide{})

		// Assert
		require.NoError(t, err)
		assert.DirExists(t, filepath.Join(baseDir, "untracked-clone"))
		require.Len(t, report, 1)
		assert.Equal(t, PruneResult{Kind: PruneNoRecord, DirName: "untracked-clone"}, report[0])
		assert.NotContains(t, updated.Marketplaces, "untracked-clone")
	})

	t.Run("drops a dead name-entry but keeps the shared dir when a sibling name is still live", func(t *testing.T) {
		// Arrange
		baseDir := t.TempDir()
		projFoo := t.TempDir()
		projBar := t.TempDir() // no longer declares this marketplace
		writeMarketplaceRC(t, projFoo, "foo", "git@example.com:acme.git")
		dirName := makeClone(t, baseDir)
		reg := &Registry{Marketplaces: map[string][]RegistryEntry{
			dirName: {
				{Name: "bar", URL: "git@example.com:acme.git", Projects: []string{projBar}},
				{Name: "foo", URL: "git@example.com:acme.git", Projects: []string{projFoo}},
			},
		}}

		// Act
		updated, report, err := Prune(baseDir, reg, MachineWide{})

		// Assert
		require.NoError(t, err)
		assert.DirExists(t, filepath.Join(baseDir, dirName))
		assert.Contains(t, report, PruneResult{Kind: PruneKept, DirName: dirName, Name: "foo", Projects: []string{projFoo}})
		assert.Contains(t, report, PruneResult{Kind: PruneDropped, DirName: dirName, Name: "bar"})
		require.Len(t, updated.Marketplaces[dirName], 1)
		assert.Equal(t, "foo", updated.Marketplaces[dirName][0].Name)
	})

	t.Run("removes the shared dir only once every name-entry is dead", func(t *testing.T) {
		// Arrange
		baseDir := t.TempDir()
		projFoo := t.TempDir() // no longer declares this marketplace
		projBar := t.TempDir() // no longer declares this marketplace
		dirName := makeClone(t, baseDir)
		reg := &Registry{Marketplaces: map[string][]RegistryEntry{
			dirName: {
				{Name: "bar", URL: "git@example.com:acme.git", Projects: []string{projBar}},
				{Name: "foo", URL: "git@example.com:acme.git", Projects: []string{projFoo}},
			},
		}}

		// Act
		updated, report, err := Prune(baseDir, reg, MachineWide{})

		// Assert
		require.NoError(t, err)
		assert.NoDirExists(t, filepath.Join(baseDir, dirName))
		assert.Contains(t, report, PruneResult{Kind: PruneRemoved, DirName: dirName, Name: "foo"})
		assert.Contains(t, report, PruneResult{Kind: PruneRemoved, DirName: dirName, Name: "bar"})
		assert.NotContains(t, updated.Marketplaces, dirName)
	})

	t.Run("a clone it can't remove keeps its entry and doesn't stop the others", func(t *testing.T) {
		// Arrange
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("needs unix permissions that bind the current user")
		}
		baseDir := t.TempDir()
		for _, dir := range []string{"a", "b", "c"} {
			require.NoError(t, os.MkdirAll(filepath.Join(baseDir, dir, "sub"), 0o755))
		}
		locked := filepath.Join(baseDir, "b")
		require.NoError(t, os.Chmod(locked, 0o500))
		t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
		reg := &Registry{Marketplaces: map[string][]RegistryEntry{
			"a": {{Name: "one"}},
			"b": {{Name: "two"}},
			"c": {{Name: "three"}},
		}}

		// Act
		updated, report, err := Prune(baseDir, reg, MachineWide{})

		// Assert
		require.NoError(t, err)
		assert.NoDirExists(t, filepath.Join(baseDir, "a"))
		assert.DirExists(t, locked)
		assert.NoDirExists(t, filepath.Join(baseDir, "c"))
		assert.Equal(t, map[string][]RegistryEntry{"b": {{Name: "two"}}}, updated.Marketplaces)
		require.Len(t, report, 3)
		assert.Equal(t, PruneFailed, report[1].Kind)
		assert.ErrorIs(t, report[1].Err, fs.ErrPermission)
	})
}

func TestPrune_machineWideRepoUnderAnotherURL(t *testing.T) {
	const machineURL = "https://git.example.test/acme/plugins.git"
	configFile := filepath.Join(t.TempDir(), "agentic.json")
	proj := t.TempDir()
	writeMarketplaceRC(t, proj, "team", "git@git.example.test:acme/plugins.git")

	dirName := CloneDirName(machineURL)
	recorded := map[string][]RegistryEntry{
		dirName: {
			{
				Name:     "acme",
				URL:      machineURL,
				Projects: []string{configFile},
			},
			{
				Name:     "team",
				URL:      machineURL,
				Projects: []string{proj},
			},
		},
	}

	t.Run("keeps both entries over two prunes while agentic.json lists the repo", func(t *testing.T) {
		// Arrange
		baseDir := t.TempDir()
		require.NoError(t, os.Mkdir(filepath.Join(baseDir, dirName), 0o755))
		machine := MachineWide{
			ConfigFile: configFile,
			Marketplaces: []agenticrc.Marketplace{{
				Name: "acme",
				URL:  machineURL,
			}},
		}
		first, _, err := Prune(baseDir, &Registry{Marketplaces: recorded}, machine)
		require.NoError(t, err)

		// Act
		second, _, err := Prune(baseDir, first, machine)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, recorded, first.Marketplaces)
		assert.Equal(t, recorded, second.Marketplaces)
		assert.DirExists(t, filepath.Join(baseDir, dirName))
	})

	t.Run("removes the clone once agentic.json no longer lists the repo", func(t *testing.T) {
		// Arrange
		baseDir := t.TempDir()
		require.NoError(t, os.Mkdir(filepath.Join(baseDir, dirName), 0o755))
		machine := MachineWide{ConfigFile: configFile}

		// Act
		updated, _, err := Prune(baseDir, &Registry{Marketplaces: recorded}, machine)

		// Assert
		require.NoError(t, err)
		assert.Empty(t, updated.Marketplaces)
		assert.NoDirExists(t, filepath.Join(baseDir, dirName))
	})
}

func Test_listsRepo(t *testing.T) {
	marketplaces := []agenticrc.Marketplace{{
		Name: "team",
		URL:  "git@git.example.test:acme/plugins.git",
	}}

	for _, tc := range []struct {
		name  string
		alias string
		url   string
		want  bool
	}{
		{
			name:  "same repo under the name",
			alias: "team",
			url:   "https://git.example.test/acme/plugins.git",
			want:  true,
		},
		{
			name:  "same repo under another name",
			alias: "renamed",
			url:   "https://git.example.test/acme/plugins.git",
		},
		{
			name:  "another repo under the name",
			alias: "team",
			url:   "https://git.example.test/acme/other.git",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			listed := listsRepo(marketplaces, tc.alias, tc.url)

			// Assert
			assert.Equal(t, tc.want, listed)
		})
	}
}

func Test_MachineWide_cloneURL(t *testing.T) {
	const url = "https://git.example.test/acme/plugins.git"
	machine := MachineWide{Marketplaces: []agenticrc.Marketplace{
		{Name: "other", URL: "https://git.example.test/acme/other.git"},
		{Name: "acme", URL: url},
	}}

	t.Run("returns the URL cloned in the dir", func(t *testing.T) {
		// Act
		got := machine.cloneURL(CloneDirName(url))

		// Assert
		assert.Equal(t, url, got)
	})

	t.Run("a dir it doesn't list has none", func(t *testing.T) {
		// Act
		got := machine.cloneURL("gone-00000000")

		// Assert
		assert.Empty(t, got)
	})
}
