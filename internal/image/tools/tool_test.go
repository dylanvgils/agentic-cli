package tools

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRuntime_InstructionsHostPath(t *testing.T) {
	// Arrange
	c := Runtime{InstructionsFile: "example/data/NOTES.md"}

	// Act
	got := c.InstructionsHostPath("/home/test")

	// Assert
	assert.Equal(t, filepath.Join("/home/test", ToolsDirName, "example", "data", "NOTES.md"), got)
}

func TestRuntime_WriteInstructions(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	c := Runtime{InstructionsFile: "example/data/NOTES.md"}

	// Act
	err := c.WriteInstructions(dir, "# Environment\n")

	// Assert
	require.NoError(t, err)
	got, err := os.ReadFile(filepath.Join(dir, ToolsDirName, "example", "data", "NOTES.md"))
	require.NoError(t, err)
	assert.Contains(t, string(got), "\n# Environment\n")
}

func TestTool_SupportsMarketplaces(t *testing.T) {
	for _, tc := range []struct {
		name   string
		script string
		want   bool
	}{
		{name: "a tool with a marketplaces script supports them", script: "echo test", want: true},
		{name: "a tool without one doesn't"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			spec := Tool{Build: Build{MarketplacesScript: tc.script}}

			// Act
			got := spec.SupportsMarketplaces()

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}
