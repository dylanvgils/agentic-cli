package clean

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
)

// DataTools returns the tools that have a data dir, unknown ones included.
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

// resolveData returns the tools in scope that have a data dir.
func (s *Service) resolveData(scope Scope) ([]string, error) {
	if scope.All && scope.Tool == "" {
		return s.DataTools()
	}

	exists, err := s.hasData(scope.Tool)
	if err != nil || !exists {
		return nil, err
	}
	return []string{scope.Tool}, nil
}

// requireData returns the unknown tool error unless tool has a data dir.
func (s *Service) requireData(tool string) error {
	exists, err := s.hasData(tool)
	if err != nil || exists {
		return err
	}
	return s.tools.Check(tool)
}

// hasData reports whether tool has a data dir of exactly that name, also on a case-insensitive file system.
func (s *Service) hasData(tool string) (bool, error) {
	names, err := s.DataTools()
	return slices.Contains(names, tool), err
}

// removeData removes the tools' data dirs, except of tools with an active run or in failedTools.
func (s *Service) removeData(failures *logging.Failures, toolNames []string, failedTools map[string]bool) {
	logging.Info("removing tool data")

	removable := skipFailed(toolNames, failedTools)
	// Else a failed check would replace a lone tool's image error
	if len(removable) == 0 {
		return
	}

	running, err := s.runs.RunningTools()
	if err != nil {
		failures.Fail("tool data", fmt.Errorf("kept all tool data: %w", err))
		return
	}
	for _, tool := range removable {
		if stepKept(tool, running[tool]) {
			continue
		}
		dir := filepath.Join(s.toolsDir(), tool)
		if err := os.RemoveAll(dir); err != nil {
			failures.Fail(tool+" data", err)
		}
	}
}

// skipFailed returns toolNames without those in failedTools, which it reports as kept.
func skipFailed(toolNames []string, failedTools map[string]bool) []string {
	var removable []string
	for _, tool := range toolNames {
		if failedTools[tool] {
			logging.Stepf("%s (image not removed, kept)", tool)
			continue
		}
		removable = append(removable, tool)
	}
	return removable
}

// toolsDir is the dir holding each tool's data dir.
func (s *Service) toolsDir() string {
	return filepath.Join(s.home, tools.ToolsDirName)
}
