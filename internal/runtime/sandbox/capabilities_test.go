package sandbox

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCapabilities_WithAgenticProxy(t *testing.T) {
	// Arrange
	caps := Capabilities{
		Features:  Features{PidsLimit: true},
		Isolation: Isolation{Boundary: BoundaryVM},
	}

	// Act
	got := caps.WithAgenticProxy()

	// Assert
	assert.Equal(t, Capabilities{
		Features: Features{
			ProxyMonitor:        true,
			PidsLimit:           true,
			PullOnlyCredentials: true,
			PathRules:           true,
		},
		Isolation: Isolation{
			Boundary:            BoundaryVM,
			CredentialsViaProxy: true,
			EgressViaProxy:      true,
		},
	}, got)
}
