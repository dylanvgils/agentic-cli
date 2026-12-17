package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox/microsandboxtest"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_builtToolNamesFunc(t *testing.T) {
	// Keep the repo's own .agenticrc.toml out of the test
	t.Chdir(t.TempDir())

	for _, tc := range []struct {
		name    string
		args    []string
		info    *docker.ImageInfo
		inspect error
	}{
		{
			name: "tool already provided",
			args: []string{"claude"},
			info: &docker.ImageInfo{Image: "agentic-claude", ID: "abc"},
		},
		{name: "none built"},
		{name: "inspect error", inspect: assert.AnError},
	} {
		t.Run(tc.name+" suggests nothing", func(t *testing.T) {
			// Arrange
			stubDocker(t, &dockertest.Fake{InspectImageFn: dockertest.InspectReturns(tc.info, tc.inspect)})

			// Act
			names, directive := builtToolNamesFunc(&cobra.Command{}, tc.args, "")

			// Assert
			assert.Equal(t, cobra.ShellCompDirectiveNoFileComp, directive)
			assert.Empty(t, names)
		})
	}

	t.Run("some built", func(t *testing.T) {
		// Arrange
		t.Chdir(t.TempDir())
		stubDocker(t, &dockertest.Fake{InspectImageFn: func(name string) (*docker.ImageInfo, error) {
			if name == "agentic-claude" {
				return &docker.ImageInfo{Image: name, ID: "abc"}, nil
			}
			return nil, nil
		}})

		// Act
		names, directive := builtToolNamesFunc(&cobra.Command{}, nil, "")

		// Assert
		assert.Equal(t, cobra.ShellCompDirectiveNoFileComp, directive)
		assert.Equal(t, []string{"claude"}, names)
	})
}

func Test_toolNamesFunc(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want []string
	}{
		{name: "suggests every known tool", want: []string{"claude", "copilot", "opencode", "pi"}},
		{name: "arg already provided suggests nothing", args: []string{"claude"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			names, directive := toolNamesFunc(nil, tc.args, "")

			// Assert
			assert.Equal(t, tc.want, names)
			assert.Equal(t, cobra.ShellCompDirectiveNoFileComp, directive)
		})
	}
}

func Test_toolNamesFunc_customTools(t *testing.T) {
	// Arrange
	storeCustomTool(t, "testtool")

	// Act
	names, _ := toolNamesFunc(nil, nil, "")

	// Assert
	assert.Equal(t, []string{"claude", "copilot", "opencode", "pi", "testtool"}, names)
}

func Test_buildToolNamesFunc(t *testing.T) {
	const toolFile = `[install]
url = "https://example.test/install.sh"
checksum = "` + testChecksum + `"
version_command = "testtool --version"
`

	for _, tc := range []struct {
		name    string
		content string
		args    []string
		want    []string
	}{
		{
			name:    "adds the project's unbuilt tools",
			content: toolFile,
			want:    []string{"claude", "copilot", "opencode", "pi", "testtool"},
		},
		{
			name:    "a broken config still suggests the known tools",
			content: "[",
			want:    []string{"claude", "copilot", "opencode", "pi"},
		},
		{
			name:    "arg already provided suggests nothing",
			content: toolFile,
			args:    []string{"claude"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			stubToolHome(t, t.TempDir())
			t.Chdir(t.TempDir())
			dir := filepath.Join(".agentic", "tools")
			require.NoError(t, os.MkdirAll(dir, 0o755))
			require.NoError(t, os.WriteFile(filepath.Join(dir, "testtool.toml"), []byte(tc.content), 0o644))

			// Act
			names, directive := buildCmd.ValidArgsFunction(&cobra.Command{}, tc.args, "")

			// Assert
			assert.Equal(t, tc.want, names)
			assert.Equal(t, cobra.ShellCompDirectiveNoFileComp, directive)
		})
	}
}

func Test_namespacesFunc(t *testing.T) {
	t.Run("returns the images' namespaces", func(t *testing.T) {
		// Arrange
		stubDocker(t, &dockertest.Fake{ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
			return []*docker.ImageInfo{{Image: "myproject-claude", Namespace: "myproject", Tool: "claude"}}, nil
		}})

		// Act
		names, directive := namespacesFunc(nil, nil, "")

		// Assert
		assert.Equal(t, cobra.ShellCompDirectiveNoFileComp, directive)
		assert.Equal(t, []string{"myproject"}, names)
	})

	t.Run("list error returns empty", func(t *testing.T) {
		// Arrange
		stubDocker(t, &dockertest.Fake{ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
			return nil, assert.AnError
		}})

		// Act
		names, directive := namespacesFunc(nil, nil, "")

		// Assert
		assert.Equal(t, cobra.ShellCompDirectiveNoFileComp, directive)
		assert.Empty(t, names)
	})
}

func Test_volumeNamesFunc(t *testing.T) {
	stubMicrosandbox(t, &microsandboxtest.Fake{})

	t.Run("adds msb volume names once", func(t *testing.T) {
		// Arrange
		stubDocker(t, &dockertest.Fake{ListVolumeNamesFn: func() ([]string, error) { return []string{"maven"}, nil }})
		stubMicrosandbox(t, &microsandboxtest.Fake{
			ListVolumeNamesFn: func() ([]string, error) { return []string{"maven", "npm"}, nil },
		})

		// Act
		names, directive := volumeNamesFunc(&cobra.Command{}, nil, "")

		// Assert
		assert.Equal(t, cobra.ShellCompDirectiveNoFileComp, directive)
		assert.Equal(t, []string{"maven", "npm"}, names)
	})

	t.Run("arg already provided returns empty", func(t *testing.T) {
		// Arrange
		stubDocker(t, &dockertest.Fake{ListVolumeNamesFn: func() ([]string, error) { return []string{"maven"}, nil }})

		// Act
		names, directive := volumeNamesFunc(&cobra.Command{}, []string{"maven"}, "")

		// Assert
		assert.Equal(t, cobra.ShellCompDirectiveNoFileComp, directive)
		assert.Empty(t, names)
	})

	t.Run("list error returns empty", func(t *testing.T) {
		// Arrange
		stubDocker(t, &dockertest.Fake{ListVolumeNamesFn: func() ([]string, error) { return nil, assert.AnError }})

		// Act
		names, directive := volumeNamesFunc(&cobra.Command{}, nil, "")

		// Assert
		assert.Equal(t, cobra.ShellCompDirectiveNoFileComp, directive)
		assert.Empty(t, names)
	})
}

func Test_dockerContextsFunc(t *testing.T) {
	t.Run("returns context names", func(t *testing.T) {
		// Arrange
		stubDocker(t, &dockertest.Fake{ListContextsFn: func() ([]string, error) { return []string{"default", "prod"}, nil }})

		// Act
		names, directive := dockerContextsFunc(&cobra.Command{}, nil, "")

		// Assert
		assert.Equal(t, cobra.ShellCompDirectiveNoFileComp, directive)
		assert.Equal(t, []string{"default", "prod"}, names)
	})

	t.Run("list error returns empty", func(t *testing.T) {
		// Arrange
		stubDocker(t, &dockertest.Fake{ListContextsFn: func() ([]string, error) { return nil, assert.AnError }})

		// Act
		names, directive := dockerContextsFunc(&cobra.Command{}, nil, "")

		// Assert
		assert.Equal(t, cobra.ShellCompDirectiveNoFileComp, directive)
		assert.Empty(t, names)
	})
}

func Test_baseLayersFunc(t *testing.T) {
	t.Run("suggests every extra layer", func(t *testing.T) {
		// Arrange
		set := layers.Builtin()

		// Act
		names, directive := baseLayersFunc(nil, nil, "")

		// Assert
		assert.Equal(t, set.Extras(), names)
		assert.Equal(t, cobra.ShellCompDirectiveNoFileComp|cobra.ShellCompDirectiveNoSpace, directive)
	})

	t.Run("after a comma suggests the remaining layers with the listed prefix", func(t *testing.T) {
		// Act
		names, _ := baseLayersFunc(nil, nil, "node,java,")

		// Assert
		assert.Equal(t, []string{"node,java,docker", "node,java,dotnet", "node,java,go"}, names)
	})
}

func Test_configFormatsFunc(t *testing.T) {
	// Act
	names, directive := configFormatsFunc(nil, nil, "")

	// Assert
	assert.Equal(t, []string{"text", "toml"}, names)
	assert.Equal(t, cobra.ShellCompDirectiveNoFileComp, directive)
}

func Test_runtimesFunc(t *testing.T) {
	// Act
	names, directive := runtimesFunc(nil, nil, "")

	// Assert
	assert.Equal(t, []string{"docker", "microsandbox"}, names)
	assert.Equal(t, cobra.ShellCompDirectiveNoFileComp, directive)
}

func Test_proxyIntegrationsFunc(t *testing.T) {
	// Act
	names, directive := proxyIntegrationsFunc(nil, nil, "")

	// Assert
	assert.Equal(t, []string{"gradle", "maven"}, names)
	assert.Equal(t, cobra.ShellCompDirectiveNoFileComp, directive)
}

func Test_proxyBackendsFunc(t *testing.T) {
	// Act
	names, directive := proxyBackendsFunc(nil, nil, "")

	// Assert
	assert.Equal(t, []string{"native", "agentic"}, names)
	assert.Equal(t, cobra.ShellCompDirectiveNoFileComp, directive)
}
