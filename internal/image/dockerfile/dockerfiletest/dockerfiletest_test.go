package dockerfiletest

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/versions"
	"github.com/stretchr/testify/assert"
)

func Test_normalize(t *testing.T) {
	pins := versions.All()
	checksums := versions.AllChecksums()

	for _, tc := range []struct {
		name     string
		content  string
		expected string
	}{
		{
			name:     "drops source comments",
			content:  "# internal/image/layers/base.go:42\nRUN true\n# cmd/proxy/main.go:7\n",
			expected: "RUN true\n",
		},
		{
			name:     "keeps other comments",
			content:  "# Install tools\n",
			expected: "# Install tools\n",
		},
		{
			name:     "names pinned arg defaults after their key",
			content:  "ARG NODE_VERSION=" + pins["node"] + "\nARG NVM_CHECKSUM=" + checksums["nvm"] + "\n",
			expected: "ARG NODE_VERSION=<versions.node>\nARG NVM_CHECKSUM=<checksums.nvm>\n",
		},
		{
			name:     "keeps non-pin arg defaults",
			content:  "ARG SKIP_INSTALL_CHECKSUM=false\nARG NODE_VERSION=22\nARG HOST_UID=1000\n",
			expected: "ARG SKIP_INSTALL_CHECKSUM=false\nARG NODE_VERSION=22\nARG HOST_UID=1000\n",
		},
		{
			name:     "keeps args without a default",
			content:  "ARG TARGETARCH\nARG NODE_VERSION\n",
			expected: "ARG TARGETARCH\nARG NODE_VERSION\n",
		},
		{
			name:     "names pinned image tags",
			content:  "FROM golang:" + pins["go"] + " AS builder\nFROM registry.example.test:5000/debian:" + pins["debian"] + "\n",
			expected: "FROM golang:<versions.go> AS builder\nFROM registry.example.test:5000/debian:<versions.debian>\n",
		},
		{
			name:     "names a pinned tag prefix and keeps its suffix",
			content:  "FROM docker:" + pins["docker"] + "-dind AS dind\n",
			expected: "FROM docker:<versions.docker>-dind AS dind\n",
		},
		{
			name:     "keeps non-pin tags",
			content:  "FROM example:nonroot AS final\nFROM example:22-slim\n",
			expected: "FROM example:nonroot AS final\nFROM example:22-slim\n",
		},
		{
			name:     "keeps untagged images",
			content:  "FROM agentic-claude AS dockerd\nFROM registry.example.test:5000/busybox\n",
			expected: "FROM agentic-claude AS dockerd\nFROM registry.example.test:5000/busybox\n",
		},
		{
			name:     "names the pinned aqua registry ref",
			content:  "    ref: v" + pins["aqua_registry"] + "\n    ref: v0.0.1\n",
			expected: "    ref: v<versions.aqua_registry>\n    ref: v0.0.1\n",
		},
		{
			name:     "names the pinned distroless debian release",
			content:  "FROM gcr.io/distroless/static-debian" + pins["distroless_debian"] + ":nonroot AS proxy\n",
			expected: "FROM gcr.io/distroless/static-debian<versions.distroless_debian>:nonroot AS proxy\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := normalize(tc.content)

			// Assert
			assert.Equal(t, tc.expected, result)
		})
	}
}
