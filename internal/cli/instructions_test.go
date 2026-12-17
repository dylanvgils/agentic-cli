package cli

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_runInstructions(t *testing.T) {
	stubDocker(t, &dockertest.Fake{})
	t.Chdir(t.TempDir())

	t.Run("prints the tool's instructions", func(t *testing.T) {
		// Act
		var err error
		out := iostreamstest.CaptureOut(t, func() {
			err = runInstructions(instructionsCmd, []string{"claude"})
		})

		// Assert
		require.NoError(t, err)
		assert.Contains(t, out, "## Installed toolchains")
		assert.Contains(t, out, "## Filesystem")
	})

	t.Run("tool without an instructions file is refused", func(t *testing.T) {
		// Arrange
		info := &docker.ImageInfo{DefinitionHash: storeCustomTool(t, "testtool")}
		require.NoError(t, addCustomTools())
		stubDocker(t, &dockertest.Fake{InspectImageFn: dockertest.InspectReturns(info, nil)})

		// Act
		err := runInstructions(instructionsCmd, []string{"testtool"})

		// Assert
		assert.EqualError(t, err, "testtool has no global instructions file")
	})
}

func Test_instructionsRequest(t *testing.T) {
	t.Run("request targets the tool's image in the resolved namespace with the runtime flags", func(t *testing.T) {
		// Arrange
		t.Chdir(t.TempDir())
		stubFlag(t, instructionsCmd, "runtime", "microsandbox")
		stubFlag(t, instructionsCmd, "namespace", "example")

		// Act
		req, namespace, err := instructionsRequest(instructionsCmd, "claude")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "claude", req.Target.ToolName)
		assert.Equal(t, "example", namespace)
		assert.Equal(t, "example", req.Flags.Namespace)
		assert.Equal(t, sandbox.RuntimeMicrosandbox, req.Flags.Runtime)
	})

	t.Run("unknown runtime returns error", func(t *testing.T) {
		// Arrange
		t.Chdir(t.TempDir())
		stubFlag(t, instructionsCmd, "runtime", "podman")

		// Act
		_, _, err := instructionsRequest(instructionsCmd, "claude")

		// Assert
		assert.ErrorContains(t, err, `unknown runtime "podman"`)
	})
}

func Test_printInstructions(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "content is printed under its heading",
			content: "## Filesystem\n",
			want:    "=> agentic/claude\n## Filesystem\n",
		},
		{
			name: "empty content prints the disabled notice",
			want: "=> agentic/claude\n   (environment instructions disabled via .agenticrc.toml [run.instructions] enabled = false)\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			out := iostreamstest.CaptureOut(t, func() { printInstructions("agentic/claude", tc.content) })

			// Assert
			assert.Equal(t, tc.want, out)
		})
	}
}
