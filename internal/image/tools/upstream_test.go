package tools

import (
	"errors"
	"net/http"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/tool"
	"github.com/stretchr/testify/assert"
)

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
			example := tool.Tool{Build: tool.Build{LatestVersion: tc.fetch}}

			// Act
			got, newer, ok := Upstream{}.LatestToolVersion(example, tc.installed)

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
		fetch := func(client *http.Client) (string, error) {
			got = client.Transport
			return "1.2.3", nil
		}
		example := tool.Tool{Build: tool.Build{LatestVersion: fetch}}
		upstream := Upstream{Transport: transport}

		// Act
		_, _, ok := upstream.LatestToolVersion(example, "1.2.3")

		// Assert
		assert.True(t, ok)
		assert.Same(t, transport, got)
	})
}
