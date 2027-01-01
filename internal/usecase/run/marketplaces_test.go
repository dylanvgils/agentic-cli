package run

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/image/marketplace"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestToolNeedsMarketplaceSync(t *testing.T) {
	acme := &agenticrc.Config{Marketplaces: []agenticrc.Marketplace{{Name: "acme", URL: "git@example.com:acme.git"}}}

	for _, tc := range []struct {
		name        string
		tool        string
		rc          *agenticrc.Config
		machineWide string
		want        bool
	}{
		{name: "tool without marketplace support returns false", tool: "opencode", rc: acme},
		{
			name: "marketplace-capable tool with no marketplaces configured returns false",
			tool: "claude",
			rc:   &agenticrc.Config{},
		},
		{name: "marketplace-capable tool with marketplaces configured returns true", tool: "claude", rc: acme, want: true},
		{
			name:        "machine-wide marketplace returns true",
			tool:        "claude",
			rc:          &agenticrc.Config{},
			machineWide: `{"marketplaces": [{"name": "acme", "url": "https://git.example.test/acme.git"}]}`,
			want:        true,
		},
		{
			name:        "invalid machine-wide marketplace returns false",
			tool:        "claude",
			rc:          &agenticrc.Config{},
			machineWide: `{"marketplaces": [{"name": "acme"}]}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			home := t.TempDir()
			if tc.machineWide != "" {
				configFile := filepath.Join(home, "agentic.json")
				require.NoError(t, os.WriteFile(configFile, []byte(tc.machineWide), 0o600))
			}

			// Act
			needs := newTestService(&dockertest.Fake{}, nil).ToolNeedsMarketplaceSync(toolConfig(tc.tool), tc.rc, home)

			// Assert
			assert.Equal(t, tc.want, needs)
		})
	}
}

func Test_Service_syncToolMarketplaces(t *testing.T) {
	acme := &agenticrc.Config{Marketplaces: []agenticrc.Marketplace{{Name: "acme", URL: "git@example.com:acme.git"}}}
	synced := func(entries []marketplace.Entry, dirFor func(marketplace.Entry) string) ([]marketplace.Result, error) {
		return []marketplace.Result{{Entry: entries[0], Dir: dirFor(entries[0])}}, nil
	}

	t.Run("tool that doesn't need marketplace sync returns nil", func(t *testing.T) {
		// Arrange
		svc := newTestService(&dockertest.Fake{}, nil)
		c := marketplaceRun(t, "/home", &agenticrc.Config{})

		// Act
		mounts, names, err := svc.syncToolMarketplaces(c)

		// Assert
		require.NoError(t, err)
		assert.Nil(t, mounts)
		assert.Nil(t, names)
	})

	t.Run("syncs configured marketplaces and returns mounts and names", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		var gotEntries []marketplace.Entry
		var gotDir string
		svc := newSyncingService(&dockertest.Fake{}, func(entries []marketplace.Entry, dirFor func(marketplace.Entry) string) ([]marketplace.Result, error) {
			gotEntries = entries
			gotDir = dirFor(entries[0])
			return []marketplace.Result{{Entry: entries[0], Dir: dirFor(entries[0])}}, nil
		})

		c := marketplaceRun(t, home, acme)

		// Act
		mounts, names, err := svc.syncToolMarketplaces(c)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []marketplace.Entry{
			{
				Name:        "acme",
				URL:         "git@example.com:acme.git",
				ProjectName: "acme",
			},
		}, gotEntries)
		wantDirName := marketplace.CloneDirName("git@example.com:acme.git")
		assert.Equal(t, filepath.Join(home, "marketplaces", wantDirName), gotDir)
		assert.Equal(t, []string{
			tools.MarketplaceMount("acme", wantDirName),
		}, mounts)
		assert.Equal(t, []string{"acme"}, names)
	})

	t.Run("dry run returns mounts and names without syncing or recording usage", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		sync := func([]marketplace.Entry, func(marketplace.Entry) string) ([]marketplace.Result, error) {
			return nil, errors.New("synced")
		}
		svc := newSyncingService(&dockertest.Fake{}, sync)
		c := marketplaceRun(t, home, acme)
		c.DryRun = true

		// Act
		mounts, names, err := svc.syncToolMarketplaces(c)

		// Assert
		require.NoError(t, err)
		cloneDir := marketplace.CloneDirName("git@example.com:acme.git")
		assert.Equal(t, []string{tools.MarketplaceMount("acme", cloneDir)}, mounts)
		assert.Equal(t, []string{"acme"}, names)
		assert.NoDirExists(t, filepath.Join(home, "marketplaces"))
	})

	t.Run("sync error is wrapped with tool name", func(t *testing.T) {
		// Arrange
		svc := newSyncingService(&dockertest.Fake{}, func([]marketplace.Entry, func(marketplace.Entry) string) ([]marketplace.Result, error) {
			return nil, fmt.Errorf("clone failed")
		})

		c := marketplaceRun(t, t.TempDir(), acme)

		// Act
		_, _, err := svc.syncToolMarketplaces(c)

		// Assert
		require.ErrorContains(t, err, "claude")
		assert.ErrorContains(t, err, "clone failed")
	})

	t.Run("records usage of this project after a successful sync", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		cwd, err := os.Getwd()
		require.NoError(t, err)
		svc := newSyncingService(&dockertest.Fake{}, synced)
		c := marketplaceRun(t, home, acme)

		// Act
		_, _, err = svc.syncToolMarketplaces(c)

		// Assert
		require.NoError(t, err)
		reg, err := marketplace.LoadRegistry(filepath.Join(home, "marketplaces"))
		require.NoError(t, err)
		entries := reg.Marketplaces[marketplace.CloneDirName("git@example.com:acme.git")]
		require.Len(t, entries, 1)
		assert.Equal(t, []string{cwd}, entries[0].Projects)
	})

	t.Run("records usage of agentic.json for a machine-wide marketplace", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		svc := newSyncingService(&dockertest.Fake{}, synced)
		c := marketplaceRun(t, home, &agenticrc.Config{})
		c.Marketplaces = []precedence.Marketplace{{
			Marketplace: acme.Marketplaces[0],
			MachineWide: true,
		}}

		// Act
		_, _, err := svc.syncToolMarketplaces(c)

		// Assert
		require.NoError(t, err)
		reg, err := marketplace.LoadRegistry(filepath.Join(home, "marketplaces"))
		require.NoError(t, err)
		entries := reg.Marketplaces[marketplace.CloneDirName("git@example.com:acme.git")]
		require.Len(t, entries, 1)
		assert.Equal(t, []string{filepath.Join(home, "agentic.json")}, entries[0].Projects)
	})

	t.Run("usage recording failure does not fail the run", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(home, "marketplaces"), nil, 0o600), "a file where the dir should be")
		svc := newSyncingService(&dockertest.Fake{}, synced)
		c := marketplaceRun(t, home, acme)

		// Act
		mounts, names, err := svc.syncToolMarketplaces(c)

		// Assert
		require.NoError(t, err)
		assert.Len(t, mounts, 1)
		assert.Equal(t, []string{"acme"}, names)
	})
}

func Test_toolMarketplaceMounts(t *testing.T) {
	t.Run("warns about a stale clone and still mounts it", func(t *testing.T) {
		// Arrange
		logs := iostreamstest.StubErr(t)
		results := []marketplace.Result{
			{
				Entry:   marketplace.Entry{Name: "acme", URL: "git@example.test:acme.git"},
				Stale:   true,
				Warning: fmt.Errorf("offline"),
			},
		}

		// Act
		mounts, names := toolMarketplaceMounts(results)

		// Assert
		assert.Len(t, mounts, 1)
		assert.Equal(t, []string{"acme"}, names)
		assert.Contains(t, logs.String(), `marketplace "acme": offline; using existing clone`)
	})
}
