package toolimage

import (
	"strings"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
)

func renderStage(stage df.Stage) string {
	return df.File{Stages: []df.Stage{stage}}.Render()
}

// testTool returns a tool named example with a minimal install and version check.
func testTool() tools.Tool {
	return tools.Tool{
		Name: "example",
		Build: tools.Build{
			Install: tools.Install{
				URL:      "https://example.test/install.sh",
				Checksum: "test-checksum",
			},
			VersionCommand: "example --version",
		},
	}
}

// heredocBody returns the file h writes, without the COPY line and the EOF marker.
func heredocBody(h df.Heredoc) string {
	rendered := h.Render()
	_, body, _ := strings.Cut(rendered, "\n")

	return strings.TrimSuffix(body, "EOF")
}
