package run

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
)

// setupToolState creates t's state dir, StateDirs and missing StateFiles.
func setupToolState(t tools.Tool, toolHome string) error {
	stateDir := filepath.Join(toolHome, tools.ToolsDirName, t.Name)
	if err := hostfs.Data.MkdirAll(stateDir); err != nil {
		return err
	}
	for _, sub := range t.Runtime.StateDirs {
		dir := filepath.Join(stateDir, filepath.FromSlash(sub))
		if err := hostfs.Data.MkdirAll(dir); err != nil {
			return err
		}
	}
	for _, file := range t.Runtime.StateFiles {
		path := filepath.Join(stateDir, filepath.FromSlash(file.Path))
		if err := writeIfMissing(path, file.Content); err != nil {
			return err
		}
	}
	return nil
}

// stateFilePaths returns the host path of each of t's StateFiles.
func stateFilePaths(t tools.Tool, toolHome string) []string {
	paths := make([]string, len(t.Runtime.StateFiles))
	for i, file := range t.Runtime.StateFiles {
		name := filepath.FromSlash(file.Path)
		paths[i] = filepath.Join(toolHome, tools.ToolsDirName, t.Name, name)
	}
	return paths
}

// writeIfMissing writes content to path unless path exists.
func writeIfMissing(path, content string) error {
	_, err := os.Stat(path)
	if !errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return hostfs.Data.WriteFile(path, []byte(content))
}
