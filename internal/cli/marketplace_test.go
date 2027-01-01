package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/marketplace"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_formatProjects(t *testing.T) {
	t.Run("empty returns untracked", func(t *testing.T) {
		// Act
		out := formatProjects(nil)

		// Assert
		assert.Equal(t, "(untracked)", out)
	})

	t.Run("flags a project dir that no longer exists", func(t *testing.T) {
		// Arrange
		existing := t.TempDir()
		missing := filepath.Join(t.TempDir(), "gone")

		// Act
		out := formatProjects([]string{existing, missing})

		// Assert
		assert.Contains(t, out, existing)
		assert.Contains(t, out, missing+" (missing)")
	})
}

func Test_runMarketplacesList(t *testing.T) {
	t.Run("no clones found", func(t *testing.T) {
		// Arrange
		withTempToolHome(t)
		logs := iostreamstest.StubErr(t)

		// Act
		err := runMarketplaceList(marketplaceListCmd, nil)

		// Assert
		require.NoError(t, err)
		assert.Contains(t, logs.String(), "no synced marketplaces found")
	})

	t.Run("lists tracked and untracked clones", func(t *testing.T) {
		// Arrange
		withTempToolHome(t)
		baseDir := filepath.Join(toolHome, "marketplaces")
		trackedDir := marketplace.CloneDirName("git@example.com:acme.git")
		require.NoError(t, os.MkdirAll(filepath.Join(baseDir, trackedDir), 0o755))
		require.NoError(t, os.MkdirAll(filepath.Join(baseDir, "untracked-clone"), 0o755))
		reg := &marketplace.Registry{Marketplaces: map[string][]marketplace.RegistryEntry{
			trackedDir: {{Name: "acme", URL: "git@example.com:acme.git", Projects: []string{"/home/user/projA"}}},
		}}
		require.NoError(t, marketplace.SaveRegistry(baseDir, reg))

		// Act
		out := iostreamstest.CaptureOut(t, func() {
			require.NoError(t, runMarketplaceList(marketplaceListCmd, nil))
		})

		// Assert
		assert.Contains(t, out, "git@example.com:acme.git")
		assert.Contains(t, out, "untracked-clone")
	})
}

func Test_runMarketplacesPrune(t *testing.T) {
	// Arrange: dirKept holds a live "foo" alongside a dead "bar" (PruneKept + PruneDropped);
	// dirRemoved holds only a dead entry (PruneRemoved); dirUntracked has no registry entry (PruneNoRecord);
	// dirShared is listed in agentic.json (PruneKept).
	withTempToolHome(t)
	logBuf := iostreamstest.StubErr(t)
	baseDir := filepath.Join(toolHome, "marketplaces")
	projFoo := t.TempDir()
	projBar := t.TempDir() // no longer declares this marketplace
	writeRC(t, projFoo, "root = true\n\n[[marketplaces]]\nname = \"foo\"\nurl = \"git@example.com:acme.git\"\n")
	dirKept := marketplace.CloneDirName("git@example.com:acme.git")
	dirRemoved := marketplace.CloneDirName("git@example.com:gone.git")
	dirShared := marketplace.CloneDirName("https://git.example.test/shared.git")
	require.NoError(t, os.MkdirAll(filepath.Join(baseDir, dirShared), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(baseDir, dirKept), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(baseDir, dirRemoved), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(baseDir, "dirUntracked"), 0o755))
	reg := &marketplace.Registry{Marketplaces: map[string][]marketplace.RegistryEntry{
		dirKept: {
			{Name: "bar", URL: "git@example.com:acme.git", Projects: []string{projBar}},
			{Name: "foo", URL: "git@example.com:acme.git", Projects: []string{projFoo}},
		},
		dirRemoved: {{Name: "gone", URL: "git@example.com:gone.git", Projects: []string{projBar}}},
		dirShared: {{
			Name: "shared",
			URL:  "https://git.example.test/shared.git",
		}},
	}}
	require.NoError(t, marketplace.SaveRegistry(baseDir, reg))
	configFile := filepath.Join(toolHome, "agentic.json")
	content := `{"marketplaces": [{"name": "shared", "url": "https://git.example.test/shared.git"}]}`
	require.NoError(t, os.WriteFile(configFile, []byte(content), 0o600))

	// Act
	err := runMarketplacePrune(marketplacePruneCmd, nil)

	// Assert: each PruneKind's message text is wired correctly
	require.NoError(t, err)
	out := logBuf.String()
	assert.Contains(t, out, "=> foo (used by "+projFoo+", kept)")
	assert.Contains(t, out, "=> shared (used by "+configFile+", kept)")
	assert.Contains(t, out, "=> bar (no project references it; clone dir kept for other name(s))")
	assert.Contains(t, out, "=> gone (no project references it)")
	assert.Contains(t, out, "agentic: warning: dirUntracked: no usage record")
	assert.Contains(t, out, "agentic: pruning 5 marketplace(s)")

	// Assert: the pruned registry is saved
	updated, err := marketplace.LoadRegistry(baseDir)
	require.NoError(t, err)
	assert.NotContains(t, updated.Marketplaces, dirRemoved)
}

func Test_runMarketplacesPrune_unreadableConfig(t *testing.T) {
	// Arrange
	withTempToolHome(t)
	baseDir := filepath.Join(toolHome, "marketplaces")
	clone := filepath.Join(baseDir, "a")
	require.NoError(t, os.MkdirAll(clone, 0o755))
	reg := &marketplace.Registry{Marketplaces: map[string][]marketplace.RegistryEntry{
		"a": {{Name: "acme"}},
	}}
	require.NoError(t, marketplace.SaveRegistry(baseDir, reg))
	configFile := filepath.Join(toolHome, "agentic.json")
	require.NoError(t, os.WriteFile(configFile, []byte("{not json"), 0o600))

	// Act
	err := runMarketplacePrune(marketplacePruneCmd, nil)

	// Assert
	require.ErrorContains(t, err, "parse "+configFile+": ")
	assert.DirExists(t, clone)
}

func Test_runMarketplacesPrune_unreadableProject(t *testing.T) {
	// Arrange
	withTempToolHome(t)
	logBuf := iostreamstest.StubErr(t)
	baseDir := filepath.Join(toolHome, "marketplaces")
	clone := filepath.Join(baseDir, "a")
	require.NoError(t, os.MkdirAll(clone, 0o755))
	proj := t.TempDir()
	writeRC(t, proj, "unknown = true\n")
	reg := &marketplace.Registry{Marketplaces: map[string][]marketplace.RegistryEntry{
		"a": {{
			Name:     "acme",
			Projects: []string{proj},
		}},
	}}
	require.NoError(t, marketplace.SaveRegistry(baseDir, reg))

	// Act
	err := runMarketplacePrune(marketplacePruneCmd, nil)

	// Assert
	require.NoError(t, err)
	assert.DirExists(t, clone)
	rcPath := filepath.Join(proj, ".agenticrc.toml")
	want := "agentic: pruning 1 marketplace(s)\n" +
		"=> acme (used by " + proj + ", kept)\n" +
		"agentic: warning: acme: can't tell if " + proj + " still uses it: " + rcPath + ": unknown keys: [unknown]\n"
	assert.Equal(t, want, logBuf.String())
}

func Test_marketplaceRows(t *testing.T) {
	t.Run("tracked dir lists one row per entry", func(t *testing.T) {
		// Arrange
		project := t.TempDir()
		reg := &marketplace.Registry{Marketplaces: map[string][]marketplace.RegistryEntry{
			"acme-dir": {
				{Name: "acme", URL: "git@example.test:acme.git", Projects: []string{project}},
				{Name: "acme-fork", URL: "git@example.test:fork.git", Stale: true},
			},
		}}

		// Act
		rows := marketplaceRows(reg, []string{"acme-dir"})

		// Assert
		assert.Equal(t, []marketplaceRow{
			{
				name:         "acme",
				url:          "git@example.test:acme.git",
				referencedBy: project,
				stale:        "no",
			},
			{
				name:         "acme-fork",
				url:          "git@example.test:fork.git",
				referencedBy: "(untracked)",
				stale:        "yes",
			},
		}, rows)
	})

	t.Run("dir without entries is untracked", func(t *testing.T) {
		// Arrange
		reg := &marketplace.Registry{}

		// Act
		rows := marketplaceRows(reg, []string{"orphan-dir"})

		// Assert
		assert.Equal(t, []marketplaceRow{
			{
				name:         "orphan-dir",
				url:          "(untracked)",
				referencedBy: "(untracked)",
			},
		}, rows)
	})
}

func Test_runMarketplacesPrune_failedClone(t *testing.T) {
	// Arrange
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs unix permissions that bind the current user")
	}
	withTempToolHome(t)
	logBuf := iostreamstest.StubErr(t)
	baseDir := filepath.Join(toolHome, "marketplaces")
	locked := filepath.Join(baseDir, "a")
	require.NoError(t, os.MkdirAll(filepath.Join(locked, "sub"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(baseDir, "b"), 0o755))
	require.NoError(t, os.Chmod(locked, 0o500))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
	reg := &marketplace.Registry{Marketplaces: map[string][]marketplace.RegistryEntry{
		"a": {{Name: "stuck"}},
		"b": {{Name: "gone"}},
	}}
	require.NoError(t, marketplace.SaveRegistry(baseDir, reg))

	// Act
	err := runMarketplacePrune(marketplacePruneCmd, nil)

	// Assert
	require.EqualError(t, err, "removal failed for stuck")
	assert.Contains(t, logBuf.String(), "agentic: warning: stuck: ")
	assert.Contains(t, logBuf.String(), "=> gone (no project references it)\n")
	saved, err := marketplace.LoadRegistry(baseDir)
	require.NoError(t, err)
	assert.Equal(t, map[string][]marketplace.RegistryEntry{"a": {{Name: "stuck"}}}, saved.Marketplaces)
}
