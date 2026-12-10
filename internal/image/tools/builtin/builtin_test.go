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

	t.Run("pins each tool's install checksum", func(t *testing.T) {
		for _, name := range registry.Names() {
			// Act
			builtinTool, _ := registry.Get(name)

			// Assert
			assert.Equal(t, tools.InstallChecksum(name), builtinTool.Build.Install.Checksum, name)
			assert.NotEmpty(t, builtinTool.Build.Install.Checksum, name)
		}
	})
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
