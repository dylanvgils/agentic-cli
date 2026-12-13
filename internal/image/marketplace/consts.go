package marketplace

// Shared constants of the package.

const (
	// MarketplacesDirName is the subdirectory under $TOOL_HOME where synced marketplace clones live.
	MarketplacesDirName = "marketplaces"

	// ResetWarning says a corrupt usage index was reset.
	ResetWarning = "marketplace usage index was unreadable and has been reset; " +
		"run agentic in your projects to record their marketplace usage again"
)
