package dockerfiletest

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func Test_normalize(t *testing.T) {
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
			name:     "replaces version and checksum args",
			content:  "ARG NODE_VERSION=26\nARG NVM_CHECKSUM=abc\nARG AQUA_CHECKSUM_AMD64=def\n",
			expected: "ARG NODE_VERSION=<pinned>\nARG NVM_CHECKSUM=<pinned>\nARG AQUA_CHECKSUM_AMD64=<pinned>\n",
		},
		{
			name:     "keeps other args",
			content:  "ARG HOST_UID=1000\nARG TARGETARCH\nARG NODE_VERSION\n",
			expected: "ARG HOST_UID=1000\nARG TARGETARCH\nARG NODE_VERSION\n",
		},
		{
			name:     "replaces image tags",
			content:  "FROM golang:1.27.5 AS builder\nFROM registry.example.test:5000/busybox:1.38.0\n",
			expected: "FROM golang:<tag> AS builder\nFROM registry.example.test:5000/busybox:<tag>\n",
		},
		{
			name:     "keeps untagged images",
			content:  "FROM agentic-claude AS dockerd\nFROM registry.example.test:5000/busybox\n",
			expected: "FROM agentic-claude AS dockerd\nFROM registry.example.test:5000/busybox\n",
		},
		{
			name:     "replaces the aqua registry ref",
			content:  "    ref: v4.601.0\n",
			expected: "    ref: v<pinned>\n",
		},
		{
			name:     "replaces the distroless debian release",
			content:  "FROM gcr.io/distroless/static-debian13:nonroot AS proxy\n",
			expected: "FROM gcr.io/distroless/static-debian<pinned>:<tag> AS proxy\n",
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
