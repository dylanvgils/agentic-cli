package claude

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
	assert.Equal(t, []sandbox.EphemeralDir{{Path: "/tmp", Size: "1g"}}, dirs)
}

func Test_mounts(t *testing.T) {
	// Act
	mounts := mounts()

	// Assert
	assert.Equal(t, []string{
		"$PWD:/workspace",
		"$TOOL_HOME/tools/claude/data:$CONTAINER_HOME/.claude",
		"$TOOL_HOME/tools/claude/.claude.json:$CONTAINER_HOME/.claude.json",
	}, mounts)
}

func TestNew(t *testing.T) {
	t.Run("keeps a data dir and a default JSON", func(t *testing.T) {
		// Act
		claude := New("test-checksum")

		// Assert
		assert.Equal(t, []string{"data"}, claude.Runtime.StateDirs)
		assert.Equal(t, []tools.StateFile{{Path: ".claude.json", Content: "{}"}}, claude.Runtime.StateFiles)
	})

	t.Run("reads the latest version as text", func(t *testing.T) {
		// Act
		claude := New("test-checksum")

		// Assert
		assert.Equal(t, version.Source{
			Format:   version.FormatText,
			Location: "https://downloads.claude.ai/claude-code-releases/latest",
		}, claude.Build.LatestVersion)
	})
}

func TestMarketplacesScript(t *testing.T) {
	// Arrange
	jq, err := exec.LookPath("jq")
	if err != nil {
		t.Skip("needs jq")
	}
	home := t.TempDir()
	marketplaces := filepath.Join(home, "marketplaces")
	require.NoError(t, os.MkdirAll(filepath.Join(marketplaces, "test-kept"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(marketplaces, "test-new"), 0o755))
	log := filepath.Join(home, "claude.log")
	list := `[
		{"name": "test-kept", "source": "directory", "installLocation": "` + marketplaces + `/test-kept"},
		{"name": "test-gone", "source": "directory", "installLocation": "` + marketplaces + `/test-gone"},
		{"name": "test-other", "source": "directory", "installLocation": "/test-elsewhere/test-other"},
		{"name": "test-git", "source": "github", "installLocation": "` + marketplaces + `/test-git"}
	]`
	path := scripttest.StubCommand(t, t.TempDir(), "claude") + ":" + filepath.Dir(jq)

	// Act
	scripttest.Run(t, scripttest.Script{
		Text: marketplacesScript,
		Vars: tools.MarketplacesVars(),
		Env: []string{
			path,
			"HOME=" + home,
			"TEST_LOG=" + log,
			"TEST_LIST=" + list,
			"AGENTIC_MARKETPLACES=test-kept,test-new,test-missing",
		},
	})

	// Assert
	got, err := os.ReadFile(log)
	require.NoError(t, err)
	want := strings.Join([]string{
		"plugin marketplace add " + marketplaces + "/test-kept --scope user",
		"plugin marketplace add " + marketplaces + "/test-new --scope user",
		"plugin marketplace remove test-gone --scope user",
	}, "\n") + "\n"
	assert.Equal(t, want, string(got))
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
	list := `[
		{"name": "acme-manifest", "source": "directory", "installLocation": "` + marketplaces + `/acme"},
		{"name": "team-manifest", "source": "directory", "installLocation": "` + marketplaces + `/team"}
	]`
	plugins := `[
		{"id": "enabled@acme-manifest", "enabled": true},
		{"id": "disabled@acme-manifest", "enabled": false}
	]`
	path := scripttest.StubCommand(t, t.TempDir(), "claude") + ":" + filepath.Dir(jq)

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
			wantCalls: "plugin install new@acme-manifest --scope user\nplugin install disabled@acme-manifest --scope user\nplugin install lint@team-manifest --scope user\n",
		},
		{
			name:      "skips an enabled plugin",
			entries:   "acme/enabled,acme/new",
			wantCalls: "plugin install new@acme-manifest --scope user\n",
		},
		{
			name:       "warns about a failed install and installs the next plugin",
			entries:    "acme/broken,acme/new",
			fail:       "broken@acme-manifest",
			wantCalls:  "plugin install broken@acme-manifest --scope user\nplugin install new@acme-manifest --scope user\n",
			wantStderr: "warning: failed to install plugin acme/broken\n",
		},
		{
			name:       "warns about an unregistered marketplace and installs the next plugin",
			entries:    "missing/dev,acme/new",
			wantCalls:  "plugin install new@acme-manifest --scope user\n",
			wantStderr: "warning: failed to install plugin missing/dev: marketplace not registered, or replaced by one with the same name\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			log := filepath.Join(t.TempDir(), "claude.log")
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
