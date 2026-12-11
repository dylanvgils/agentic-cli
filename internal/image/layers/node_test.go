package layers

import (
	"testing"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/stretchr/testify/assert"
)

func Test_nodeLayer(t *testing.T) {
	// Arrange
	layer := nodeLayer("test-version", "test-nvm-version", "test-nvm-checksum")

	// Act
	stage := layer.Stage("base", "test-version")

	// Assert
	result := df.File{Stages: []df.Stage{stage}}.Render()
	assert.Contains(t, result, "NVM_VERSION=test-nvm-version")
	assert.Contains(t, result, "NVM_CHECKSUM=test-nvm-checksum")
	assert.Contains(t, result, "NVM_DIR=/usr/local/nvm")
	assert.Contains(t, result, "nvm-sh/nvm/v${NVM_VERSION}/install.sh")
	for _, bin := range []string{"node", "npm", "npx"} {
		assert.Contains(t, result, "/usr/local/bin/"+bin)
	}
	assert.Contains(t, result, "nvm cache clear")
}
