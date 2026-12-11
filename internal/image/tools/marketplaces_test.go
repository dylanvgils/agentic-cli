package tools

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCopilotMarketplacesScript(t *testing.T) {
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
	runScript(t, scriptRun{
		name: "copilot-marketplaces.sh",
		vars: defaultMarketplacesVars(),
		env: []string{
			stubCommand(t, t.TempDir(), "copilot"),
			"HOME=" + home,
			"TEST_LOG=" + log,
			"TEST_LIST=" + list,
			"AGENTIC_MARKETPLACES=test-kept,test-new,test-missing",
		},
	})

	// Assert
	assert.Equal(t, "plugin marketplace add "+marketplaces+"/test-new\nplugin marketplace remove --force test-gone\n", readFile(t, log))
}

func TestClaudeMarketplacesScript(t *testing.T) {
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
	path := stubCommand(t, t.TempDir(), "claude") + ":" + filepath.Dir(jq)

	// Act
	runScript(t, scriptRun{
		name: "claude-marketplaces.sh",
		vars: defaultMarketplacesVars(),
		env: []string{
			path,
			"HOME=" + home,
			"TEST_LOG=" + log,
			"TEST_LIST=" + list,
			"AGENTIC_MARKETPLACES=test-kept,test-new,test-missing",
		},
	})

	// Assert
	want := strings.Join([]string{
		"plugin marketplace add " + marketplaces + "/test-kept --scope user",
		"plugin marketplace add " + marketplaces + "/test-new --scope user",
		"plugin marketplace remove test-gone --scope user",
	}, "\n") + "\n"
	assert.Equal(t, want, readFile(t, log))
}
