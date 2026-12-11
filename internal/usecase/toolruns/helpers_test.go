package toolruns

import (
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/builtin"
)

// builtinRegistry returns a registry of the built-in tools.
func builtinRegistry() *tools.Registry {
	builtinTools := builtin.Tools()
	return tools.NewRegistry(builtinTools...)
}
