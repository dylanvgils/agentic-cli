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
	log := filepath.Join(home, "claude.log")
	list := `[
		{"name": "test-kept", "source": "directory", "installLocation": "` + marketplaces + `/test-kept"},
		{"name": "test-gone", "source": "directory", "installLocation": "` + marketplaces + `/test-gone"},
		{"name": "test-git", "source": "github", "installLocation": "` + marketplaces + `/test-git"}
	]`
	plugins := `[
		{"id": "enabled@test-kept", "enabled": true},
		{"id": "disabled@test-kept", "enabled": false}
	]`
	path := scripttest.StubCommand(t, t.TempDir(), "claude") + ":" + filepath.Dir(jq)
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
		"plugin marketplace add " + marketplaces + "/test-kept --scope user",
		"plugin marketplace add " + marketplaces + "/test-new --scope user",
		"plugin marketplace remove test-gone --scope user",
		"plugin install disabled@test-kept --scope user",
	}, "\n") + "\n"
	assert.Equal(t, want, string(got))
}
