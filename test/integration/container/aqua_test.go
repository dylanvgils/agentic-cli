//go:build integration

package container

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/test/integration/platform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// oldAquaRC pins a long-superseded golangci-lint, with a comment the rewrite must keep.
const oldAquaRC = `root = true

[build]
aqua_packages = [
  "golangci/golangci-lint@v2.0.0", # linter
]
`

// TestAquaUpdate checks agentic aqua update bumps a pin in place through the real aqua helper container.
func TestAquaUpdate(t *testing.T) {
	// Arrange
	platform.SkipWithoutInternet(t, "api.github.com")
	dir := platform.TempDirIn(t, platform.RootDir())
	rcPath := filepath.Join(dir, ".agenticrc.toml")
	require.NoError(t, os.WriteFile(rcPath, []byte(oldAquaRC), 0o600))

	// Act
	out, err := platform.AgenticCmdIn(dir, "aqua", "update", "--yes").CombinedOutput()

	// Assert
	require.NoError(t, err, string(out))
	data, readErr := os.ReadFile(rcPath)
	require.NoError(t, readErr)
	assert.NotContains(t, string(data), "golangci/golangci-lint@v2.0.0")
	assert.Regexp(t, `"golangci/golangci-lint@v2\.\d+\.\d+", # linter`, string(data))
	assert.Contains(t, string(out), "agentic build")
}

// TestAquaSearch checks agentic aqua search finds a registry package with its latest version through the real aqua helper container.
func TestAquaSearch(t *testing.T) {
	// Arrange
	platform.SkipWithoutInternet(t, "api.github.com")

	// Act
	out, err := platform.AgenticCmd("aqua", "search", "golangci/golangci-lint").CombinedOutput()

	// Assert
	require.NoError(t, err, string(out))
	assert.Regexp(t, `golangci/golangci-lint@v2\.\d+\.\d+`, string(out))
}
