package sidecars

import (
	"flag"
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/dockerfile/dockerfiletest"
)

// update rewrites the expected Dockerfiles instead of comparing against them.
var update = flag.Bool("update", false, "rewrite the expected Dockerfiles in testdata/golden")

func TestSidecarDockerfiles_golden(t *testing.T) {
	for _, tc := range []struct {
		name     string
		generate func() string
	}{
		{
			name:     "proxy-release",
			generate: func() string { return GenerateProxyDockerfile("v1.2.3", "") },
		},
		{
			name:     "proxy-dev",
			generate: func() string { return GenerateProxyDockerfile("dev", "") },
		},
		{
			name:     "dind",
			generate: func() string { return GenerateDindDockerfile("") },
		},
		{
			name:     "aqua",
			generate: func() string { return GenerateAquaDockerfile("") },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			path := filepath.Join("testdata", "golden", tc.name+".Dockerfile")

			// Act
			content := tc.generate()

			// Assert
			dockerfiletest.AssertGolden(t, path, content, *update)
		})
	}
}
