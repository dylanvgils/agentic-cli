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

func Test_marketplaceCommands(t *testing.T) {
	// Arrange
	jq, err := exec.LookPath("jq")
	if err != nil {
		t.Skip("needs jq")
	}
	home := t.TempDir()
	marketplaces := filepath.Join(home, "marketplaces")
	require.NoError(t, os.MkdirAll(filepath.Join(marketplaces, "test-kept"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(marketplaces, "test-new"), 0o755))
	log := filepath.Join(home, "copilot.log")
	list := `[
		{"name": "test-kept", "source": "Local: ` + marketplaces + `/test-kept", "isDefault": false},
		{"name": "test-gone", "source": "Local: ` + marketplaces + `/test-gone", "isDefault": false},
		{"name": "test-git", "source": "GitHub: example/test-git", "isDefault": true}
	]`
	plugins := `[
		{"name": "enabled", "marketplace": "test-kept", "enabled": true},
		{"name": "disabled", "marketplace": "test-kept", "enabled": false}
	]`
	path := scripttest.StubCommand(t, t.TempDir(), "copilot") + ":" + filepath.Dir(jq)
	script := scripttest.Script{
		Text: tools.MarketplacesScript(marketplaceCommands),
		Vars: tools.MarketplacesVars(),
		Env: []string{
			path,
			"HOME=" + home,
			"TEST_LOG=" + log,
			"TEST_LIST=" + list,
			"TEST_PLUGINS=" + plugins,
			"AGENTIC_MARKETPLACES=test-kept,test-new",
			"AGENTIC_MARKETPLACE_PLUGINS=test-kept/enabled,test-kept/disabled",
		},
	}

	// Act
	scripttest.Run(t, script)

	// Assert
	got, err := os.ReadFile(log)
	require.NoError(t, err)
	want := strings.Join([]string{
		"plugin marketplace add " + marketplaces + "/test-new",
		"plugin marketplace remove --force test-gone",
		"plugin install disabled@test-kept",
	}, "\n") + "\n"
	assert.Equal(t, want, string(got))
}
