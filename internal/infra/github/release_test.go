package github

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLatestTag(t *testing.T) {
	// Arrange
	base := &recordingTransport{body: `{"tag_name":"v1.5.0"}`}
	client := &http.Client{Transport: base}

	// Act
	tag, err := LatestTag(client, "example/tool")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "v1.5.0", tag)
	assert.Equal(t, "https://api.github.com/repos/example/tool/releases/latest", base.req.URL.String())
}

func Test_latestTag(t *testing.T) {
	t.Run("returns tag_name", func(t *testing.T) {
		// Arrange
		srv := stubStatusServer(t, http.StatusOK, `{"tag_name":"v1.5.0"}`)

		// Act
		tag, err := latestTag(http.DefaultClient, srv.URL)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "v1.5.0", tag)
	})

	for _, tc := range []struct {
		name    string
		status  int
		body    string
		wantErr string
	}{
		{
			name:    "names the token when GitHub rejects it",
			status:  http.StatusUnauthorized,
			wantErr: "GitHub API returned HTTP 401; check the GitHub token in GITHUB_TOKEN or agentic secret github-public",
		},
		{
			name:    "returns error on another non-200 response",
			status:  http.StatusForbidden,
			wantErr: "GitHub API returned HTTP 403",
		},
		{
			name:    "returns error on invalid JSON",
			status:  http.StatusOK,
			body:    "not json",
			wantErr: "invalid character 'o' in literal null (expecting 'u')",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			srv := stubStatusServer(t, tc.status, tc.body)

			// Act
			_, err := latestTag(http.DefaultClient, srv.URL)

			// Assert
			require.EqualError(t, err, tc.wantErr)
		})
	}
}
