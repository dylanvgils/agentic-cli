package toolruns

import (
	"github.com/dylanvgils/agentic-cli/internal/image/tool"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/builtin"
)

// builtinRegistry returns a registry of the built-in tools.
func builtinRegistry() *tool.Registry {
	builtinTools := builtin.Tools()
	return tool.NewRegistry(builtinTools...)
}
