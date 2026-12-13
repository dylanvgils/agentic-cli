package migrations

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
)

// MoveStateToDataDirs moves Copilot's state from TOOL_HOME/tools/copilot and Pi's from TOOL_HOME/tools/pi/agent into
// each tool's data dir, like the other tools'. Safe to retry after a partial failure.
func MoveStateToDataDirs(toolHome string) error {
	toolsDir := filepath.Join(toolHome, "tools")
	if err := moveCopilotState(filepath.Join(toolsDir, "copilot")); err != nil {
		return fmt.Errorf("move copilot state: %w", err)
	}

	piDir := filepath.Join(toolsDir, "pi")
	if err := moveIfNeeded(filepath.Join(piDir, "agent"), filepath.Join(piDir, "data")); err != nil {
		return fmt.Errorf("move pi state: %w", err)
	}
	return nil
}

// moveCopilotState moves dir's contents into dir/data, through a sibling so dir can't land inside itself.
func moveCopilotState(dir string) error {
	staging := dir + ".migrating"
	if err := moveIfNeeded(dir, staging); err != nil {
		return err
	}

	if _, err := os.Stat(staging); os.IsNotExist(err) {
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
