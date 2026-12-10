package main

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestExcludesCLIDependencies ensures this binary never links the CLI's Docker/tools/Cobra code, even transitively.
func TestExcludesCLIDependencies(t *testing.T) {
	// Arrange
	forbidden := []string{
		"github.com/dylanvgils/agentic-cli/internal/runtime/docker",
		"github.com/dylanvgils/agentic-cli/internal/image/tool",
		"github.com/dylanvgils/agentic-cli/internal/image/tools",
		"github.com/dylanvgils/agentic-cli/internal/cli",
		"github.com/spf13/cobra",
	}

	// Act
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	require.NoError(t, err)
	deps := strings.Split(strings.TrimSpace(string(out)), "\n")

	// Assert
	for _, pkg := range forbidden {
		assert.NotContains(t, deps, pkg)
	}
}
