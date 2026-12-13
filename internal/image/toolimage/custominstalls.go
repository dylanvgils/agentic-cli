package toolimage

import (
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/buildsteps"
	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
)

// customInstallsStage adds one RUN per custom install; unlike extras, always applied.
func customInstallsStage(prevStage string, installs []agenticrc.CustomInstall) df.Stage {
	stage := df.NewStage(df.From{Image: prevStage, As: "custom-installs"}).
		Add(buildsteps.PipefailShell())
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
