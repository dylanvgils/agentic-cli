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
		assert.Equal(t, versions.InstallChecksum(builtinTool.Name), checksum, builtinTool.Name)
		assert.NotEmpty(t, checksum, builtinTool.Name)
	}
	assert.Equal(t, []string{"claude", "copilot", "opencode", "pi"}, names)
}
