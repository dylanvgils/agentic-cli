package selfupdate

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReleases_LatestVersion(t *testing.T) {
	// Arrange
	transport := &fakeTransport{
		status: http.StatusOK,
		body:   `{"tag_name":"v1.5.0"}`,
	}
	releases := Releases{Transport: transport}

	// Act
	version, err := releases.LatestVersion()

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "v1.5.0", version)
	assert.Equal(t, []string{"https://api.github.com/repos/dylanvgils/agentic-cli/releases/latest"}, transport.urls)
}
