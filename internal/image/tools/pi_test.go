package tools

import (
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPiEphemeralDirs_returnsExpected(t *testing.T) {
	// Act
	dirs := piEphemeralDirs()

	// Assert
	assert.Equal(t, []sandbox.EphemeralDir{
		{Path: "/tmp", Size: "1g"},
		{Path: "$CONTAINER_HOME/.npm", Size: "1g"},
	}, dirs)
}

func TestPiMounts_returnsExpected(t *testing.T) {
	// Act
	mounts := piMounts()

	// Assert
	assert.Equal(t, []string{
		"$PWD:/workspace",
		"$TOOL_HOME/tools/pi/agent:$CONTAINER_HOME/.pi/agent",
	}, mounts)
}

func TestPiStage(t *testing.T) {
	// Act
	result := renderStage(buildToolStage(builtinTool(t, toolPi), "node", ImageInfo{}))

	// Assert - checksum-verified managed install in /opt/pi
	assert.Contains(t, result, "PI_INSTALL_CHECKSUM="+defaultChecksums.PiInstall)
	assert.Contains(t, result, "PI_CODING_AGENT_DIR=/opt/pi")
	assert.Contains(t, result, "curl -fsSL https://pi.dev/install.sh -o /tmp/pi_install.sh")
	assert.Contains(t, result, "ln -sf /opt/pi/bin/pi /usr/local/bin/pi")
	assert.Contains(t, result, "PI_SKIP_VERSION_CHECK=1")
	assert.Contains(t, result, "ripgrep")
	assert.Contains(t, result, "fd-find")
}

func TestSetupPi_createsAgentDir(t *testing.T) {
	// Arrange
	dir := t.TempDir()

	// Act
	err := setupPi(dir)

	// Assert
	require.NoError(t, err)
	assert.DirExists(t, filepath.Join(dir, ToolsDirName, "pi", "agent"))
}
