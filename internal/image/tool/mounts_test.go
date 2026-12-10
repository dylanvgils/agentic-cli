package tool

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/marketplace"
	"github.com/stretchr/testify/assert"
)

func TestMarketplaceMount(t *testing.T) {
	// Arrange
	url := "git@example.com:acme/marketplace.git"
	dirName := marketplace.CloneDirName(url)

	// Act
	spec := MarketplaceMount("acme", url)

	// Assert
	assert.Equal(t, "$TOOL_HOME/marketplaces/"+dirName+":$CONTAINER_HOME/marketplaces/acme:ro", spec)
}
