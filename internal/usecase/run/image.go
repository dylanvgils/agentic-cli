package run

import (
	"fmt"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
)

// requireImage returns the image's info and errors if it doesn't exist locally, hinting at --namespace if the tool has images under other namespaces.
func (s *Service) requireImage(image, tool string) (*docker.ImageInfo, error) {
	info, err := s.docker.InspectImage(image)
	if err != nil {
		return nil, err
	}
	if info != nil {
		return info, nil
	}

	filter := docker.ToolFilter(tool)
	images, err := s.docker.ListAllImages(filter)
	if err != nil {
		return nil, err
	}

	var namespaces []string
	for _, img := range images {
		namespaces = append(namespaces, img.Namespace)
	}

	if len(namespaces) == 0 {
		return nil, fmt.Errorf("image %q not found; run \"agentic build %s\" to build it", image, tool)
	}

	noun := "namespace"
	if len(namespaces) > 1 {
		noun = "namespaces"
	}
	return nil, fmt.Errorf("image %q not found; %q is available under %s %s - use --namespace or run \"agentic build %s\"",
		image, tool, noun, strings.Join(namespaces, ", "), tool)
}
