package builtin

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegistry(t *testing.T) {
	registry := Registry()

	t.Run("lists the built-in tools", func(t *testing.T) {
		// Act
		names := registry.Names()

		// Assert
		assert.Equal(t, []string{"claude", "copilot", "opencode", "pi"}, names)
	})

	for _, name := range registry.Names() {
		t.Run(name+" builds its stage as its own user from a pinned install", func(t *testing.T) {
			// Arrange
			builtinTool, _ := registry.Get(name)

			// Act
			result, err := tools.GenerateDockerfile(builtinTool, tools.BuildOptions{})

			// Assert
			require.NoError(t, err)
			assert.NotEmpty(t, builtinTool.Build.Install.Checksum)
			assert.Contains(t, result, "useradd -l -u ${HOST_UID} -g ${HOST_GID} -m -s /bin/bash --non-unique "+name)
			assert.Contains(t, result, "TOOL_HOME=/home/"+name)
			assert.Contains(t, result, "agentic-version-"+name)
			assert.Contains(t, result, "exec "+name)
		})
	}
}

func TestRegistry_stages(t *testing.T) {
	registry := Registry()

	for _, tc := range []struct {
		tool string
		want []string
	}{
		{
			tool: "claude",
			want: []string{
				"curl -fsSL https://claude.ai/install.sh -o /tmp/claude_install.sh",
				`claude plugin marketplace add "$dir" --scope user`,
				`claude plugin marketplace remove "$name" --scope user`,
			},
		},
		{
			tool: "copilot",
			want: []string{
				"curl -fsSL https://gh.io/copilot-install -o /tmp/copilot_install.sh",
				`copilot plugin marketplace add "$dir"`,
				`copilot plugin marketplace remove --force "$name"`,
			},
		},
		{
			tool: "opencode",
			want: []string{
				"curl -fsSL https://opencode.ai/v2/install -o /tmp/opencode_install.sh",
				"bash /tmp/opencode_install.sh --no-modify-path",
			},
		},
		{
			tool: "pi",
			want: []string{
				"FROM node AS tool",
				"PI_CODING_AGENT_DIR=/opt/pi",
				"curl -fsSL https://pi.dev/install.sh -o /tmp/pi_install.sh",
				"ln -sf /opt/pi/bin/pi /usr/local/bin/pi",
				"PI_SKIP_VERSION_CHECK=1",
				"ripgrep",
				"fd-find",
			},
		},
	} {
		t.Run(tc.tool+" renders its install and entrypoint", func(t *testing.T) {
			// Arrange
			builtinTool, _ := registry.Get(tc.tool)

			// Act
			result, err := tools.GenerateDockerfile(builtinTool, tools.BuildOptions{})

			// Assert
			require.NoError(t, err)
			for _, want := range tc.want {
				assert.Contains(t, result, want)
			}
		})
	}
}
