package run

import (
	"fmt"

	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
)

// requireDockerLayer errors if req's image exists but lacks the docker layer its Docker daemon needs.
func (r dockerRunner) requireDockerLayer(req Request) error {
	image, tool := req.Target.ImageName, req.Target.ToolName
	info, err := r.docker.InspectImage(image)
	if err != nil {
		return err
	}
	// A missing image is reported by requireImage, which runs next
	if info == nil || info.HasLayer(toolimage.LayerDocker) {
		return nil
	}

	return fmt.Errorf("%s needs the docker CLI in %q; rebuild with \"agentic build %s --base docker\"", dindSource(req), image, tool)
}
