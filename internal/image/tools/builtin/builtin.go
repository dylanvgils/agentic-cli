// Package builtin lists the tools agentic ships with.
package builtin

import (
	"github.com/dylanvgils/agentic-cli/internal/image/tool"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/claude"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/copilot"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/opencode"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/pi"
)

// Tools returns the built-in tools, sorted by name.
func Tools() []tool.Tool {
	claudeChecksum := tools.InstallChecksum("claude")
	copilotChecksum := tools.InstallChecksum("copilot")
	opencodeChecksum := tools.InstallChecksum("opencode")
	piChecksum := tools.InstallChecksum("pi")

	return []tool.Tool{
		claude.New(claudeChecksum),
		copilot.New(copilotChecksum),
		opencode.New(opencodeChecksum),
		pi.New(piChecksum),
	}
}
