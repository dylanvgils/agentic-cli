// Package builtin lists the tools agentic ships with.
package builtin

import (
	"fmt"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/claude"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/copilot"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/opencode"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/pi"
	"github.com/dylanvgils/agentic-cli/internal/image/versions"
)

// Tools returns the built-in tools, sorted by name.
func Tools() []tools.Tool {
	claudeChecksum := mustInstallChecksum("claude")
	copilotChecksum := mustInstallChecksum("copilot")
	opencodeChecksum := mustInstallChecksum("opencode")
	piChecksum := mustInstallChecksum("pi")

	return []tools.Tool{
		claude.New(claudeChecksum),
		copilot.New(copilotChecksum),
		opencode.New(opencodeChecksum),
		pi.New(piChecksum),
	}
}

// mustInstallChecksum returns tool's pinned install checksum, panicking when checksums.json lacks it since that's a build
// mistake.
func mustInstallChecksum(tool string) string {
	checksum, ok := versions.InstallChecksum(tool)
	if !ok {
		panic(fmt.Sprintf("builtin: no %s_install checksum in image/versions/checksums.json", tool))
	}
	return checksum
}
