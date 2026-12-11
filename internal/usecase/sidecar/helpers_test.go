package sidecar

import (
	"time"

	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
)

// recordBuilds returns a dockertest.Fake reporting every image missing, and a getter for the images built.
func recordBuilds() (*dockertest.Fake, func() []string) {
	var built []string
	fake := &dockertest.Fake{
		BuildProxyImageFn: func(image, _, _ string, _ toolimage.BuildOptions) error {
			built = append(built, image)
			return nil
		},
		BuildDindImageFn: func(image string, _ toolimage.BuildOptions) error {
			built = append(built, image)
			return nil
		},
	}
	return fake, func() []string { return built }
}

// formatTestLabelTime formats t like agentic's image timestamp labels.
func formatTestLabelTime(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05Z")
}
