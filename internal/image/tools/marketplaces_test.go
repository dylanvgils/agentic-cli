package tools

import (
	"os"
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
