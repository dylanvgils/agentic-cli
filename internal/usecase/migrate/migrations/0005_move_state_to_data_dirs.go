package migrations

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
)

// MoveStateToDataDirs moves Copilot's and Pi's state into each tool's data dir, like the other tools'. Safe to retry
// after a partial failure.
func MoveStateToDataDirs(toolHome string) error {
	toolsDir := filepath.Join(toolHome, "tools")
	if err := moveCopilotState(toolsDir); err != nil {
		return fmt.Errorf("move copilot state: %w", err)
	}
	if err := movePiState(toolsDir); err != nil {
		return fmt.Errorf("move pi state: %w", err)
	}
	return nil
}

// moveCopilotState moves tools/copilot into tools/copilot/data, through a sibling so the dir can't land inside itself.
func moveCopilotState(toolsDir string) error {
	dir := filepath.Join(toolsDir, "copilot")
	staging := dir + ".migrating"
	if err := moveIfNeeded(dir, staging); err != nil {
		return err
	}

	if _, err := os.Stat(staging); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}

	if err := hostfs.Data.MkdirAll(dir); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	data := filepath.Join(dir, "data")
	return moveIfNeeded(staging, data)
}

// movePiState renames tools/pi/agent to tools/pi/data.
func movePiState(toolsDir string) error {
	dir := filepath.Join(toolsDir, "pi")
	agent := filepath.Join(dir, "agent")
	data := filepath.Join(dir, "data")
	return moveIfNeeded(agent, data)
}
