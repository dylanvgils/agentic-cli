package migrate

import "github.com/dylanvgils/agentic-cli/internal/usecase/migrate/migrations"

// changelog is the ordered record of every Migration shipped - append-only, prunable from the front once no supported TOOL_HOME predates the oldest remaining entry.
var changelog = []Migration{
	{Version: 1, Description: "baseline", Apply: migrations.Baseline},
	{Version: 2, Description: "relocate tool state under tools/ and proxy logs under logs/ with a proxy_ prefix", Apply: migrations.MoveToolAndProxyDirs},
	{Version: 3, Description: "move trust, approvals and update checks from agentic.json to state.json", Apply: migrations.SplitStateFile},
	{Version: 4, Description: "rename marketplaces/.usage.json to marketplaces/index.json", Apply: migrations.RenameMarketplaceIndex},
	{Version: 5, Description: "move tools/copilot into tools/copilot/data and tools/pi/agent to tools/pi/data", Apply: migrations.MoveStateToDataDirs},
}
