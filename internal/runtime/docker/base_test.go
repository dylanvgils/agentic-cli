package docker

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClient_PullBase(t *testing.T) {
	wantPull := []string{
		"pull",
		"--quiet",
		"debian:13-slim",
	}

	for _, tc := range []struct {
		name string
		base string
		want bool
	}{
		{
			name: "an image starting with the base's layers is built on it",
			base: `{"RootFS":{"Layers":["sha256:a","sha256:b"]}}`,
			want: true,
		},
		{
			name: "an image with other layers isn't",
			base: `{"RootFS":{"Layers":["sha256:c"]}}`,
		},
		{
			name: "a base with more layers than the image isn't its base",
			base: `{"RootFS":{"Layers":["sha256:a","sha256:b","sha256:c","sha256:d","sha256:e"]}}`,
		},
		{
			name: "a base without layers never matches",
			base: `{}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			client := newTestClient()
			var pulled []string
			fakeOf(client).run = func(args ...string) (string, error) {
				if args[0] == "pull" {
					pulled = args
					return "", nil
				}
				if args[len(args)-1] == "debian:13-slim" {
					return tc.base, nil
				}
				return `{"RootFS":{"Layers":["sha256:a","sha256:b","sha256:tool"]}}`, nil
			}

			// Act
			got, err := client.PullBase("agentic-claude", "debian:13-slim")

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
			assert.Equal(t, wantPull, pulled)
		})
	}

	t.Run("a failed pull is an error", func(t *testing.T) {
		// Arrange
		client := newTestClient()
		fakeOf(client).run = func(...string) (string, error) { return "", errors.New("unreachable") }

		// Act
		_, err := client.PullBase("agentic-claude", "debian:13-slim")

		// Assert
		assert.EqualError(t, err, "pull debian:13-slim: unreachable")
	})
}
