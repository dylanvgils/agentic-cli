package tools

import (
	_ "embed" // for syncMarketplacesScript

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
)

// syncMarketplacesScript syncs marketplaces and plugins through a tool's commands.
//
//go:embed marketplaces.sh
var syncMarketplacesScript string

// MarketplacesScriptVars are a MarketplacesScript's template values.
type MarketplacesScriptVars struct {
	// Dir is the marketplaces dir under the container home.
	Dir string
}

// MarketplacesVars returns the values images bake in.
func MarketplacesVars() MarketplacesScriptVars {
	return MarketplacesScriptVars{Dir: agentichome.MarketplacesDirName}
}

// MarketplacesScript returns the sync script for a tool; commands defines the list_* and tool_* functions it calls.
func MarketplacesScript(commands string) string {
	return commands + "\n" + syncMarketplacesScript
}
