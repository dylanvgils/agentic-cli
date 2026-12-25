package copilot

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/buildsteps/scripttest"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/version"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_ephemeralDirs(t *testing.T) {
	// Act
	dirs := ephemeralDirs()

	// Assert
	assert.Equal(t, []sandbox.EphemeralDir{
		{Path: "/tmp", Size: "1g"},
		{Path: "$CONTAINER_HOME/.cache", Size: "1g"},
	}, dirs)
}

func Test_mounts(t *testing.T) {
	// Act
	mounts := mounts()

	// Assert
	assert.Equal(t, []string{
		"$PWD:/workspace",
		"$TOOL_HOME/tools/copilot/data:$CONTAINER_HOME/.copilot",
	}, mounts)
}

func TestNew(t *testing.T) {
	t.Run("reads the latest version from GitHub releases", func(t *testing.T) {
		// Act
		copilot := New("test-checksum")

		// Assert
		assert.Equal(t, version.Source{
			Format:   version.FormatGitHub,
			Location: "github/copilot-cli",
		}, copilot.Build.LatestVersion)
	})
}

func TestMarketplacesScript(t *testing.T) {
	// Arrange
	home := t.TempDir()
	marketplaces := filepath.Join(home, "marketplaces")
	require.NoError(t, os.MkdirAll(filepath.Join(marketplaces, "test-kept"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(marketplaces, "test-new"), 0o755))
	log := filepath.Join(home, "copilot.log")
	list := strings.Join([]string{
		"Marketplaces:",
		"  test-kept (Local: " + marketplaces + "/test-kept)",
		"  test-gone (Local: " + marketplaces + "/test-gone)",
		"  test-other (Local: /test-elsewhere/test-other)",
	}, "\n")

	// Act
	scripttest.Run(t, scripttest.Script{
		Text: marketplacesScript,
		Vars: tools.MarketplacesVars(),
		Env: []string{
			scripttest.StubCommand(t, t.TempDir(), "copilot"),
			"HOME=" + home,
			"TEST_LOG=" + log,
			"TEST_LIST=" + list,
			"AGENTIC_MARKETPLACES=test-kept,test-new,test-missing",
		},
	})

	// Assert
	got, err := os.ReadFile(log)
	require.NoError(t, err)
	assert.Equal(t, "plugin marketplace add "+marketplaces+"/test-new\nplugin marketplace remove --force test-gone\n", string(got))
}

func TestMarketplacesScript_plugins(t *testing.T) {
	jq, err := exec.LookPath("jq")
	if err != nil {
		t.Skip("needs jq")
	}
	home := t.TempDir()
	marketplaces := filepath.Join(home, "marketplaces")
	require.NoError(t, os.MkdirAll(filepath.Join(marketplaces, "acme"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(marketplaces, "team"), 0o755))
	list := strings.Join([]string{
		"Marketplaces:",
		"  acme-manifest (Local: " + marketplaces + "/acme)",
		"  team-manifest (Local: " + marketplaces + "/team)",
	}, "\n")
	plugins := `[
		{"name": "enabled", "marketplace": "acme-manifest", "enabled": true},
		{"name": "disabled", "marketplace": "acme-manifest", "enabled": false}
	]`
	path := scripttest.StubCommand(t, t.TempDir(), "copilot") + ":" + filepath.Dir(jq)

	for _, tc := range []struct {
		name       string
		entries    string
		fail       string
		wantCalls  string
		wantStderr string
	}{
		{
			name:      "installs a plugin that isn't enabled by its manifest name",
			entries:   "acme/new,acme/disabled,team/lint",
			wantCalls: "plugin install new@acme-manifest\nplugin install disabled@acme-manifest\nplugin install lint@team-manifest\n",
		},
		{
			name:      "skips an enabled plugin",
			entries:   "acme/enabled,acme/new",
			wantCalls: "plugin install new@acme-manifest\n",
		},
		{
			name:       "warns about a failed install and installs the next plugin",
			entries:    "acme/broken,acme/new",
			fail:       "broken@acme-manifest",
			wantCalls:  "plugin install broken@acme-manifest\nplugin install new@acme-manifest\n",
			wantStderr: "warning: failed to install plugin acme/broken\n",
		},
		{
			name:       "warns about an unregistered marketplace and installs the next plugin",
			entries:    "missing/dev,acme/new",
			wantCalls:  "plugin install new@acme-manifest\n",
			wantStderr: "warning: failed to install plugin missing/dev: marketplace not registered, or replaced by one with the same name\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			log := filepath.Join(t.TempDir(), "copilot.log")
			script := scripttest.Script{
				Text: marketplacesScript,
				Vars: tools.MarketplacesVars(),
				Env: []string{
					path,
					"HOME=" + home,
					"TEST_LOG=" + log,
					"TEST_LIST=" + list,
					"TEST_PLUGINS=" + plugins,
					"TEST_FAIL_INSTALL=" + tc.fail,
					"AGENTIC_MARKETPLACE_PLUGINS=" + tc.entries,
				},
			}

			// Act
			_, stderr := scripttest.Run(t, script)

			// Assert
			calls, err := os.ReadFile(log)
			require.NoError(t, err)
			assert.Equal(t, tc.wantCalls, string(calls))
			assert.Equal(t, tc.wantStderr, stderr)
		})
	}
}
