package cli

import (
	"os"
	"path/filepath"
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

	t.Run("warns when a corrupt index was reset", func(t *testing.T) {
		// Arrange
		withTempToolHome(t)
		logs := iostreamstest.StubErr(t)
		baseDir := filepath.Join(toolHome, "marketplaces")
		require.NoError(t, os.MkdirAll(filepath.Join(baseDir, "example-clone"), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(baseDir, "index.json"), []byte("{not json"), 0o600))

		// Act
		out := iostreamstest.CaptureOut(t, func() {
			require.NoError(t, runMarketplaceList(marketplaceListCmd, nil))
		})

		// Assert
		assert.Equal(t, "agentic: warning: "+marketplace.ResetWarning+"\n", logs.String())
		assert.Contains(t, out, "example-clone")
	})
}

func Test_runMarketplacesPrune(t *testing.T) {
	// Arrange: dirKept holds a live "foo" alongside a dead "bar" (PruneKept + PruneDropped);
	// dirRemoved holds only a dead entry (PruneRemoved); dirUntracked has no registry entry (PruneNoRecord).
	withTempToolHome(t)
	logBuf := iostreamstest.StubErr(t)
	baseDir := filepath.Join(toolHome, "marketplaces")
	projFoo := t.TempDir()
	projBar := t.TempDir() // no longer declares this marketplace
	writeRC(t, projFoo, "root = true\n\n[[marketplaces]]\nname = \"foo\"\nurl = \"git@example.com:acme.git\"\n")
	dirKept := marketplace.CloneDirName("git@example.com:acme.git")
	dirRemoved := marketplace.CloneDirName("git@example.com:gone.git")
	require.NoError(t, os.MkdirAll(filepath.Join(baseDir, dirKept), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(baseDir, dirRemoved), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(baseDir, "dirUntracked"), 0o755))
	reg := &marketplace.Registry{Marketplaces: map[string][]marketplace.RegistryEntry{
		dirKept: {
			{Name: "bar", URL: "git@example.com:acme.git", Projects: []string{projBar}},
			{Name: "foo", URL: "git@example.com:acme.git", Projects: []string{projFoo}},
		},
		dirRemoved: {{Name: "gone", URL: "git@example.com:gone.git", Projects: []string{projBar}}},
	}}
	require.NoError(t, marketplace.SaveRegistry(baseDir, reg))

	// Act
	err := runMarketplacePrune(marketplacePruneCmd, nil)

	// Assert: each PruneKind's message text is wired correctly
	require.NoError(t, err)
	out := logBuf.String()
	assert.Contains(t, out, "kept: foo (used by "+projFoo+")")
	assert.Contains(t, out, "dropped: bar (no project references it")
	assert.Contains(t, out, "removed: gone (no project references it)")
	assert.Contains(t, out, "agentic: warning: dirUntracked: no usage record")
	assert.Contains(t, out, "agentic: pruning 4 marketplace(s)")

	// Assert: the pruned registry is saved
	updated, err := marketplace.LoadRegistry(baseDir)
	require.NoError(t, err)
	assert.NotContains(t, updated.Marketplaces, dirRemoved)
}

func Test_marketplaceRows(t *testing.T) {
	t.Run("tracked dir lists one row per entry", func(t *testing.T) {
		// Arrange
		project := t.TempDir()
		registry := &marketplace.Registry{Marketplaces: map[string][]marketplace.RegistryEntry{
			"acme-dir": {
				{Name: "acme", URL: "git@example.test:acme.git", Projects: []string{project}},
				{Name: "acme-fork", URL: "git@example.test:fork.git", Stale: true},
			},
		}}

		// Act
		rows := marketplaceRows(registry, []string{"acme-dir"})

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
		registry := &marketplace.Registry{}

		// Act
		rows := marketplaceRows(registry, []string{"orphan-dir"})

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
