package migrations

import (
	"fmt"
	"path/filepath"
)

// RenameMarketplaceIndex renames TOOL_HOME/marketplaces/.usage.json to index.json. Safe to retry after a partial failure.
func RenameMarketplaceIndex(toolHome string) error {
	dir := filepath.Join(toolHome, "marketplaces")
	src := filepath.Join(dir, ".usage.json")
	dst := filepath.Join(dir, "index.json")
	if err := moveIfNeeded(src, dst); err != nil {
		return fmt.Errorf("rename marketplace index: %w", err)
	}
	return nil
}
