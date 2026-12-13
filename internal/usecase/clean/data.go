package clean

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
)

// DataTools returns the tools that have a data dir, those agentic no longer knows included.
func (s *Service) DataTools() ([]string, error) {
	entries, err := os.ReadDir(s.toolsDir())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

// resolveData returns the tools in scope that have a data dir: every one with All and no tool, else scope.Tool's.
func (s *Service) resolveData(scope Scope) ([]string, error) {
	if scope.All && scope.Tool == "" {
		return s.DataTools()
	}

	if !isToolDirName(scope.Tool) {
		return nil, fmt.Errorf("invalid tool name %q", scope.Tool)
	}
	exists, err := s.hasData(scope.Tool)
	if err != nil || !exists {
		return nil, err
	}
	return []string{scope.Tool}, nil
}

// requireData returns nil when tool, one agentic doesn't know, has a data dir, else the unknown tool error.
func (s *Service) requireData(tool string) error {
	if isToolDirName(tool) {
		exists, err := s.hasData(tool)
		if err != nil || exists {
			return err
		}
	}
	return s.tools.Check(tool)
}

// hasData reports whether tool has a data dir.
func (s *Service) hasData(tool string) (bool, error) {
	dir := filepath.Join(s.toolsDir(), tool)
	info, err := os.Stat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return info.IsDir(), nil
}

// removeData removes each tool's data dir, keeping those of tools with an active run.
func (s *Service) removeData(toolNames []string) error {
	logging.Info("removing tool data")

	running := s.runs.RunningTools()
	for _, tool := range toolNames {
		if stepKept(tool, running[tool]) {
			continue
		}
		dir := filepath.Join(s.toolsDir(), tool)
		if err := os.RemoveAll(dir); err != nil {
			return err
		}
	}
	return nil
}

// toolsDir is the dir holding each tool's data dir.
func (s *Service) toolsDir() string {
	return filepath.Join(s.home, tools.ToolsDirName)
}

// isToolDirName reports whether name is a single path element, so it can't reach outside the tools dir.
func isToolDirName(name string) bool {
	return filepath.IsLocal(name) && !strings.ContainsAny(name, `/\`) && name != "."
}
