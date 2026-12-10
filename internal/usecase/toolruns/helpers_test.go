package toolruns

import (
	"github.com/dylanvgils/agentic-cli/internal/image/tool"
)

// testRegistry returns a registry of tools with only names.
func testRegistry() *tool.Registry {
	return tool.NewRegistry(
		tool.Tool{Name: "claude"},
		tool.Tool{Name: "copilot"},
		tool.Tool{Name: "opencode"},
	)
}
