package tools

import (
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_fetchTextVersion(t *testing.T) {
	// Arrange
	url := serveUpstream(t, http.StatusOK, "2.1.185\n")

	// Act
	version, err := fetchTextVersion(http.DefaultClient, url)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "2.1.185", version)
}

func Test_fetchJSONVersion(t *testing.T) {
	t.Run("returns the version field", func(t *testing.T) {
		// Arrange
		url := serveUpstream(t, http.StatusOK, `{"channel":"latest","version":"2.0.31"}`)

		// Act
		version, err := fetchJSONVersion(http.DefaultClient, url)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "2.0.31", version)
	})

	t.Run("returns error when version is missing", func(t *testing.T) {
		// Arrange
		url := serveUpstream(t, http.StatusOK, `{"channel":"latest"}`)

		// Act
		_, err := fetchJSONVersion(http.DefaultClient, url)

		// Assert
		assert.Error(t, err)
	})
}

func Test_fetchBody(t *testing.T) {
	t.Run("returns body of a 200 response", func(t *testing.T) {
		// Arrange
		url := serveUpstream(t, http.StatusOK, "body")

		// Act
		body, err := fetchBody(http.DefaultClient, url)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "body", string(body))
	})

	t.Run("returns error on non-200 response", func(t *testing.T) {
		// Arrange
		url := serveUpstream(t, http.StatusNotFound, "")

		// Act
		_, err := fetchBody(http.DefaultClient, url)

		// Assert
		assert.Error(t, err)
	})
}

func TestUpstream_LatestToolVersion(t *testing.T) {
	latest := func(version string, err error) func(*http.Client) (string, error) {
		return func(*http.Client) (string, error) { return version, err }
	}

	for _, tc := range []struct {
		name       string
		fetch      func(*http.Client) (string, error)
		installed  string
		wantLatest string
		wantNewer  bool
		wantOK     bool
	}{
		{name: "empty installed version returns not ok", fetch: latest("1.2.3", nil)},
		{name: "no fetcher configured returns not ok", installed: "1.2.3"},
		{name: "fetch error returns not ok", fetch: latest("", errors.New("network error")), installed: "1.2.3"},
		{
			name:       "matching versions returns ok and not newer",
			fetch:      latest("v1.2.3", nil),
			installed:  "1.2.3",
			wantLatest: "1.2.3",
			wantOK:     true,
		},
		{
			name:       "differing versions returns ok and newer with normalized latest",
			fetch:      latest("v9.9.9", nil),
			installed:  "1.2.3",
			wantLatest: "9.9.9",
			wantNewer:  true,
			wantOK:     true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			stubLatestVersion(t, "claude", tc.fetch)

			// Act
			got, newer, ok := Upstream{}.LatestToolVersion("claude", tc.installed)

			// Assert
			assert.Equal(t, tc.wantLatest, got)
			assert.Equal(t, tc.wantNewer, newer)
			assert.Equal(t, tc.wantOK, ok)
		})
	}
}

func TestParseVersion(t *testing.T) {
	// Act
	result := ParseVersion("claude v3.7.0")

	// Assert
	assert.Equal(t, "3.7.0", result)

	t.Run("fetches through Transport", func(t *testing.T) {
		// Arrange
		transport := http.DefaultTransport
		var got http.RoundTripper
		stubLatestVersion(t, "claude", func(client *http.Client) (string, error) {
			got = client.Transport
			return "1.2.3", nil
		})
		upstream := Upstream{Transport: transport}

		// Act
		_, _, ok := upstream.LatestToolVersion("claude", "1.2.3")

		// Assert
		assert.True(t, ok)
		assert.Same(t, transport, got)
	})
}
