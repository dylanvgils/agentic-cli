package builtin

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/versions"
	"github.com/stretchr/testify/assert"
)

func TestTools(t *testing.T) {
	// Act
	builtinTools := Tools()

	// Assert - sorted, each with its pinned install checksum
	names := make([]string, len(builtinTools))
	for i, builtinTool := range builtinTools {
		names[i] = builtinTool.Name
		checksum := builtinTool.Build.Install.Checksum
		pinned, _ := versions.InstallChecksum(builtinTool.Name)
		assert.Equal(t, pinned, checksum, builtinTool.Name)
		assert.NotEmpty(t, checksum, builtinTool.Name)
	}
	assert.Equal(t, []string{"claude", "copilot", "opencode", "pi"}, names)
}

func Test_mustInstallChecksum(t *testing.T) {
	// Act + Assert
	assert.PanicsWithValue(t, "builtin: no test-unknown_install checksum in image/versions/checksums.json", func() {
		mustInstallChecksum("test-unknown")
	})
}
