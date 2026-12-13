package tools

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestStateMount(t *testing.T) {
	for _, tc := range []struct {
		name string
		sub  string
		want string
	}{
		{
			name: "mounts a sub path of the tool's state dir",
			sub:  "data",
			want: "$TOOL_HOME/tools/example/data:$CONTAINER_HOME/.example",
		},
		{
			name: "an empty sub mounts the whole state dir",
			want: "$TOOL_HOME/tools/example:$CONTAINER_HOME/.example",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := StateMount("example", tc.sub, "$CONTAINER_HOME/.example")

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func TestMarketplaceMount(t *testing.T) {
	// Arrange
	cloneDir := "marketplace-0123abcd"

	// Act
	spec := MarketplaceMount("acme", cloneDir)

	// Assert
	assert.Equal(t, "$TOOL_HOME/marketplaces/marketplace-0123abcd:$CONTAINER_HOME/marketplaces/acme:ro", spec)
}
