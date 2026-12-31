package agentichome

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/stretchr/testify/require"
)

// symlinkOrSkip creates link pointing at target, skipping the test where symlinks need privileges.
func symlinkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on windows")
	}
	require.NoError(t, os.Symlink(target, link))
}

// loadToolFile returns testtool as loaded from a project's tool file with content.
func loadToolFile(t *testing.T, content string) agenticrc.Tool {
	t.Helper()
	project := t.TempDir()
	dir := filepath.Join(project, ".agentic", "tools")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "testtool.toml"), []byte(content), 0o644))

	loaded, err := agenticrc.Load(project)
	require.NoError(t, err)
	tool, ok := loaded.Config.Tool("testtool")
	require.True(t, ok)
	return tool
}

// writeFile writes content to name below dir, creating its parents, and returns its path.
func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	return path
}
