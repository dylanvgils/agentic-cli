package preload

import (
	"errors"
	"os"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox/microsandboxtest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestService_Preload(t *testing.T) {
	images := []string{"agentic-claude", "agentic-pi"}

	for _, tc := range []struct {
		name       string
		config     string
		images     []string
		missing    error
		failing    string
		wantLoaded []string
		wantOut    string
	}{
		{
			name:   "does nothing by default",
			config: `{}`,
			images: images,
		},
		{
			name:       "copies each image when enabled",
			config:     `{"preload_microsandbox": true}`,
			images:     images,
			wantLoaded: images,
		},
		{
			name:    "does nothing without images",
			config:  `{"preload_microsandbox": true}`,
			missing: errors.New("msb not found"),
		},
		{
			name:    "warns once when msb is missing",
			config:  `{"preload_microsandbox": true}`,
			images:  images,
			missing: errors.New("msb not found"),
			wantOut: "agentic: warning: images not preloaded into microsandbox: msb not found\n",
		},
		{
			name:       "a failed image doesn't stop the others",
			config:     `{"preload_microsandbox": true}`,
			images:     images,
			failing:    "agentic-claude",
			wantLoaded: []string{"agentic-pi"},
			wantOut:    "agentic: warning: agentic-claude not preloaded into microsandbox: disk full\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			home := t.TempDir()
			path := agentichome.ConfigFile(home)
			require.NoError(t, os.WriteFile(path, []byte(tc.config), 0o600))

			var loaded []string
			m := &microsandboxtest.Fake{
				AvailableFn: func() error { return tc.missing },
				EnsureImageFn: func(_ microsandbox.ImageSource, image string) (string, error) {
					if image == tc.failing {
						return "", errors.New("disk full")
					}
					loaded = append(loaded, image)
					return image, nil
				},
			}
			svc := New(&dockertest.Fake{}, m, home)

			// Act
			out := iostreamstest.CaptureErr(t, func() { svc.Preload(tc.images) })

			// Assert
			assert.Equal(t, tc.wantLoaded, loaded)
			assert.Equal(t, tc.wantOut, out)
		})
	}
}
