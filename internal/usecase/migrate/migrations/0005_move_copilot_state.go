package migrations

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
)

// MoveCopilotState moves TOOL_HOME/tools/copilot into TOOL_HOME/tools/copilot/data, like the other tools' state.
// Safe to retry after a partial failure.
func MoveCopilotState(toolHome string) error {
	dir := filepath.Join(toolHome, "tools", "copilot")
	// A sibling first, so the dir can't land inside itself
	staging := dir + ".migrating"
	if err := moveIfNeeded(dir, staging); err != nil {
		return fmt.Errorf("move copilot state: %w", err)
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
	if err := moveIfNeeded(staging, data); err != nil {
		return fmt.Errorf("move copilot state: %w", err)
	}
	return nil
}
