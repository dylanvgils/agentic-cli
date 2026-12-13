package buildsteps

import (
	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
)

// renderStage renders stage alone.
func renderStage(stage df.Stage) string {
	return df.File{Stages: []df.Stage{stage}}.Render()
}
