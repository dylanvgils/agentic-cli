// Package builtin lists the tools agentic ships with.
package builtin

import (
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/claude"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/copilot"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/opencode"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/pi"
	"github.com/dylanvgils/agentic-cli/internal/image/versions"
)

// Tools returns the built-in tools, sorted by name.
func Tools() []tools.Tool {
	claudeChecksum := versions.InstallChecksum("claude")
	copilotChecksum := versions.InstallChecksum("copilot")
	opencodeChecksum := versions.InstallChecksum("opencode")
	piChecksum := versions.InstallChecksum("pi")

	return []tools.Tool{
		claude.New(claudeChecksum),
		copilot.New(copilotChecksum),
		opencode.New(opencodeChecksum),
		pi.New(piChecksum),
	}
}
