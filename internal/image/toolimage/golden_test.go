package toolimage

import (
	"flag"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/dockerfile/dockerfiletest"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/builtin"
	"github.com/dylanvgils/agentic-cli/internal/image/tools/claude"
	"github.com/dylanvgils/agentic-cli/internal/image/versions"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// update rewrites the expected Dockerfiles instead of comparing against them.
var update = flag.Bool("update", false, "rewrite the expected Dockerfiles in testdata/golden")

func TestGenerateDockerfile_golden(t *testing.T) {
	set := layers.Builtin()

	for _, tool := range builtin.Tools() {
		t.Run(tool.Name, func(t *testing.T) {
			// Arrange
			path := filepath.Join("testdata", "golden", tool.Name+"-default.Dockerfile")

			// Act
			content, err := GenerateDockerfile(tool, set, BuildOptions{})

			// Assert
			require.NoError(t, err)
			dockerfiletest.AssertGolden(t, path, content, *update)
		})
	}
}

// One tool is enough, as build options add the same steps for every tool.
func TestGenerateDockerfile_goldenOptions(t *testing.T) {
	set := layers.Builtin()
	checksum, ok := versions.InstallChecksum("claude")
	require.True(t, ok)
	tool := claude.New(checksum)

	for _, tc := range []struct {
		name string
		opts BuildOptions
	}{
		{
			name: "all-extras",
			opts: BuildOptions{BaseOverride: set.Extras()},
		},
		{
			name: "kitchen-sink",
			opts: BuildOptions{
				Registry:     "registry.example.test",
				BaseOverride: []string{"node"},
				AptPackages:  []string{"jq"},
				AquaPackages: []string{"cli/cli@v2.0.0"},
				CustomInstalls: []agenticrc.CustomInstall{{
					Name: "example",
					Run:  []string{"echo example"},
				}},
				Versions: map[string]string{"node": "22"},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			path := filepath.Join("testdata", "golden", "claude-"+tc.name+".Dockerfile")

			// Act
			content, err := GenerateDockerfile(tool, set, tc.opts)

			// Assert
			require.NoError(t, err)
			dockerfiletest.AssertGolden(t, path, content, *update)
		})
	}
}

func TestGenerateDockerfile_goldenCustomTool(t *testing.T) {
	// Arrange
	cfg := agenticrc.Tool{
		Name: "testtool",
		Install: agenticrc.ToolInstall{
			URL:            "https://example.test/install.sh",
			Checksum:       strings.Repeat("a", 64),
			Args:           []string{"--quiet", "two words", "$HOME"},
			After:          []string{"rm -rf $HOME/.cache"},
			PathDirs:       []string{".local/bin"},
			AsUser:         true,
			VersionCommand: "testtool --version",
		},
		Build: agenticrc.ToolBuild{
			Bases:       []string{"node"},
			AptPackages: []string{"ripgrep"},
			HomeDirs:    []string{".testtool"},
			Env:         map[string]string{"TESTTOOL_NO_UPDATE": "1"},
		},
	}
	tool := tools.FromConfig(cfg)
	set := layers.Builtin()
	path := filepath.Join("testdata", "golden", "custom-testtool.Dockerfile")

	// Act
	content, err := GenerateDockerfile(tool, set, BuildOptions{})

	// Assert
	require.NoError(t, err)
	dockerfiletest.AssertGolden(t, path, content, *update)
}

func TestGenerateDockerdDockerfile_golden(t *testing.T) {
	// Arrange
	path := filepath.Join("testdata", "golden", "dockerd.Dockerfile")

	// Act
	content := GenerateDockerdDockerfile("agentic-claude", "claude")

	// Assert
	dockerfiletest.AssertGolden(t, path, content, *update)
}

func TestBuiltinTools_extrasExist(t *testing.T) {
	set := layers.Builtin()
	extras := set.Extras()

	for _, tool := range builtin.Tools() {
		t.Run(tool.Name, func(t *testing.T) {
			for _, extra := range tool.Build.Extras {
				// Act
				found := slices.Contains(extras, extra)

				// Assert
				assert.True(t, found, "tool %q needs unknown layer %q (valid: %v)", tool.Name, extra, extras)
			}
		})
	}
}
