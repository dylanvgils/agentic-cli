package run

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/network/proxy"
	"github.com/stretchr/testify/assert"
)

func Test_flaggedKinds(t *testing.T) {
	// Arrange
	refused := hostCount("localhost", 1)
	summary := proxy.Summary{Refused: refused}

	// Act
	kinds := flaggedKinds(summary, false)

	// Assert
	assert.Equal(t, []proxyKind{
		{
			title: "Local or private addresses, blocked",
			hint:  refusedHint,
			hosts: refused,
		},
	}, kinds, "kinds without entries are left out")
}

func Test_allowedHostsLine(t *testing.T) {
	// Act
	line := allowedHostsLine([]string{"a.example.test", "b.example.test"})

	// Assert
	assert.Equal(t, `allowed_hosts = ["a.example.test", "b.example.test"]`, line)
}
