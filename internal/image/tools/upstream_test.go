package tools

import (
	"errors"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/tool"
	"github.com/stretchr/testify/assert"
)

func TestUpstream_LatestToolVersion(t *testing.T) {
	text := tool.LatestVersion{
		Format: tool.VersionText,
		Source: "https://example.test/latest",
	}

	for _, tc := range []struct {
		name       string
		src        tool.LatestVersion
		body       string
		err        error
		installed  string
		wantLatest string
		wantNewer  bool
		wantOK     bool
		wantURLs   []string
	}{
		{name: "empty installed version returns not ok", src: text, body: "1.2.3"},
		{name: "no source returns not ok", installed: "1.2.3"},
		{
			name:      "unknown format returns not ok",
			src:       tool.LatestVersion{Format: "test-unknown", Source: "https://example.test/latest"},
			installed: "1.2.3",
		},
		{
			name:      "fetch error returns not ok",
			src:       text,
			err:       errors.New("network error"),
			installed: "1.2.3",
			wantURLs:  []string{"https://example.test/latest"},
		},
		{
			name:       "matching versions returns ok and not newer",
			src:        text,
			body:       "v1.2.3\n",
			installed:  "1.2.3",
			wantLatest: "1.2.3",
			wantOK:     true,
			wantURLs:   []string{"https://example.test/latest"},
		},
		{
			name:       "text source returns ok and newer with normalized latest",
			src:        text,
			body:       "v9.9.9\n",
			installed:  "1.2.3",
			wantLatest: "9.9.9",
			wantNewer:  true,
			wantOK:     true,
			wantURLs:   []string{"https://example.test/latest"},
		},
		{
			name:       "json source reads the version field",
			src:        tool.LatestVersion{Format: tool.VersionJSON, Source: "https://example.test/latest.json"},
			body:       `{"version": "9.9.9"}`,
			installed:  "1.2.3",
			wantLatest: "9.9.9",
			wantNewer:  true,
			wantOK:     true,
			wantURLs:   []string{"https://example.test/latest.json"},
		},
		{
			name:       "github source reads the latest release tag",
			src:        tool.LatestVersion{Format: tool.VersionGitHub, Source: "example/test-repo"},
			body:       `{"tag_name": "v9.9.9"}`,
			installed:  "1.2.3",
			wantLatest: "9.9.9",
			wantNewer:  true,
			wantOK:     true,
			wantURLs:   []string{"https://api.github.com/repos/example/test-repo/releases/latest"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			transport := &recordingTransport{
				body: tc.body,
				err:  tc.err,
			}
			upstream := Upstream{
				Transport: transport,
				Tools:     fetchingRegistry(tc.src),
			}

			// Act
			got, newer, ok := upstream.LatestToolVersion("claude", tc.installed)

			// Assert
			assert.Equal(t, tc.wantLatest, got)
			assert.Equal(t, tc.wantNewer, newer)
			assert.Equal(t, tc.wantOK, ok)
			assert.Equal(t, tc.wantURLs, transport.urls)
		})
	}
}

func TestParseVersion(t *testing.T) {
	// Act
	result := ParseVersion("claude v3.7.0")

	// Assert
	assert.Equal(t, "3.7.0", result)
}
