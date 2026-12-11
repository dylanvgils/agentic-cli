package layers

import (
	"testing"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/stretchr/testify/assert"
)

func Test_dockerLayer(t *testing.T) {
	// Arrange
	layer := dockerLayer("test-version")

	// Act
	stage := layer.Stage("base", "test-version")

	// Assert - the CLI and plugins from the signed repo only
	rendered := df.File{Stages: []df.Stage{stage}}.Render()
	assert.Contains(t, rendered, "'Signed-By: /etc/apt/keyrings/docker.asc'")
	assert.Contains(t, rendered, "> /etc/apt/sources.list.d/docker.sources")
	assert.Contains(t, rendered, "docker-buildx-plugin docker-compose-plugin")
	assert.NotContains(t, rendered, "docker-ce ", "the daemon runs in the sidecar, never in the tool image")
}
