package run

import (
	"fmt"

	"github.com/dylanvgils/agentic-cli/internal/image/layers"
)

// requireDockerLayer errors if req's image exists but lacks the docker layer its Docker daemon needs.
func requireDockerLayer(d Docker, req Request) error {
	image, tool := req.Target.ImageName, req.Target.ToolName
	info, err := d.InspectImage(image)
	if err != nil {
		return err
	}
	// A missing image is reported by requireImage, which runs next
	if info == nil || info.HasLayer(layers.DockerName) {
		return nil
	}

	return fmt.Errorf("%s needs the docker CLI in %q; rebuild with \"agentic build %s --base docker\"", dindSource(req), image, tool)
}
