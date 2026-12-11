package toolimage

import (
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
)

// customInstallsStage builds one RUN per declared custom install; applied unconditionally, not gated by a --<name> flag like the extras.
func customInstallsStage(prevStage string, installs []agenticrc.CustomInstall) df.Stage {
	stage := df.NewStage(df.From{Image: prevStage, As: "custom-installs"}).
		Add(layers.PipefailShell())
	for _, install := range installs {
		blocks := make([]df.Block, len(install.Run))
		for i, line := range install.Run {
			blocks[i] = df.Block{Lines: []string{line}}
		}
		blocks[0].Comment = install.Name
		stage.Add(df.Run{Blocks: blocks})
	}
	return stage.Build()
}
