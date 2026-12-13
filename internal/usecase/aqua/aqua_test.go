package aqua

import (
	"errors"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/sidecars"
	"github.com/dylanvgils/agentic-cli/internal/infra/redact"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestService_startAqua(t *testing.T) {
	t.Run("builds the image on the registry's base and holds the token", func(t *testing.T) {
		// Arrange
		var opts sidecars.BuildOptions
		d := &dockertest.Fake{
			BuildAquaImageFn: func(o sidecars.BuildOptions) error {
				opts = o
				return nil
			},
		}

		// Act
		session, err := New(d, fakeToken("test-secret")).startAqua("registry.example.test")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, sidecars.BuildOptions{Registry: "registry.example.test"}, opts)
		assert.Equal(t, redact.String("test-secret"), session.token)
	})

	t.Run("refuses when the image build fails", func(t *testing.T) {
		// Arrange
		d := &dockertest.Fake{
			BuildAquaImageFn: func(sidecars.BuildOptions) error { return errors.New("build failed") },
		}

		// Act
		_, err := New(d, fakeToken("")).startAqua("")

		// Assert
		require.EqualError(t, err, "build failed")
	})
}
