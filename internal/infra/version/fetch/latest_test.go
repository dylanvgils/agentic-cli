package fetch

import (
	"errors"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/infra/version"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFetcher_Latest(t *testing.T) {
	for _, tc := range []struct {
		name     string
		src      version.Source
		body     string
		want     string
		wantURLs []string
	}{
		{
			name: "text source returns the body",
			src: version.Source{
				Format:   version.FormatText,
				Location: "https://example.test/latest",
			},
			body:     "v9.9.9\n",
			want:     "v9.9.9",
			wantURLs: []string{"https://example.test/latest"},
		},
		{
			name: "json source reads the version field",
			src: version.Source{
				Format:   version.FormatJSON,
				Location: "https://example.test/latest.json",
			},
			body:     `{"version": "9.9.9"}`,
			want:     "9.9.9",
			wantURLs: []string{"https://example.test/latest.json"},
		},
		{
			name: "github source reads the latest release tag",
			src: version.Source{
				Format:   version.FormatGitHub,
				Location: "example/test-repo",
			},
			body:     `{"tag_name": "v9.9.9"}`,
			want:     "v9.9.9",
			wantURLs: []string{"https://api.github.com/repos/example/test-repo/releases/latest"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			transport := &recordingTransport{body: tc.body}
			fetcher := Fetcher{Transport: transport}

			// Act
			result, err := fetcher.Latest(tc.src)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, result)
			assert.Equal(t, tc.wantURLs, transport.urls)
		})
	}

	t.Run("unknown format returns an error", func(t *testing.T) {
		// Arrange
		transport := &recordingTransport{}
		fetcher := Fetcher{Transport: transport}
		src := version.Source{
			Format:   "test-unknown",
			Location: "https://example.test/latest",
		}

		// Act
		_, err := fetcher.Latest(src)

		// Assert
		require.EqualError(t, err, `unknown version format "test-unknown"`)
		assert.Empty(t, transport.urls)
	})

	t.Run("fetch error is returned", func(t *testing.T) {
		// Arrange
		transport := &recordingTransport{err: errors.New("network error")}
		fetcher := Fetcher{Transport: transport}
		src := version.Source{
			Format:   version.FormatText,
			Location: "https://example.test/latest",
		}

		// Act
		_, err := fetcher.Latest(src)

		// Assert
		require.ErrorContains(t, err, "network error")
		assert.Equal(t, []string{"https://example.test/latest"}, transport.urls)
	})
}
