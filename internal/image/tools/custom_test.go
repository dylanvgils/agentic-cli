package tools

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFromConfig(t *testing.T) {
	cfg := agenticrc.Tool{
		Name:            "testtool",
		InstallURL:      "https://example.test/install.sh",
		InstallChecksum: "test-checksum",
		InstallArgs:     []string{"--quiet"},
		InstallAfter:    []string{"rm -rf /root/.cache"},
		InstallAsUser:   true,
		VersionCommand:  "testtool --version",
		Bases:           []string{"python"},
		AptPackages:     []string{"ripgrep"},
		HomeDirs:        []string{".testtool"},
		Env: map[string]string{
			"TESTTOOL_B": "2",
			"TESTTOOL_A": "1",
		},
		AllowedHosts:      []string{"example.test"},
		CredentialPresets: []string{agenticrc.PresetAnthropic},
		State: []agenticrc.ToolState{
			{
				Name: "config",
				Path: "$CONTAINER_HOME/.testtool",
			},
		},
		Instructions: "$CONTAINER_HOME/.testtool/rules/AGENTS.md",
	}

	t.Run("maps every field", func(t *testing.T) {
		// Act
		tool := FromConfig(cfg)

		// Assert
		want := Tool{
			Name: "testtool",
			Build: Build{
				Install: Install{
					URL:      "https://example.test/install.sh",
					Checksum: "test-checksum",
					Args:     []string{"--quiet"},
					AsUser:   true,
					After:    []string{"rm -rf /root/.cache"},
				},
				AptPackages: []string{"ripgrep"},
				Extras:      []string{"python"},
				Env: []Env{
					{Key: "TESTTOOL_A", Value: "1"},
					{Key: "TESTTOOL_B", Value: "2"},
				},
				HomeDirs:       []string{".testtool"},
				VersionCommand: "testtool --version",
			},
			Runtime: Runtime{
				StateDirs: []string{"config"},
				Mounts: []string{
					"$PWD:/workspace",
					"$TOOL_HOME/tools/testtool/config:$CONTAINER_HOME/.testtool",
				},
				EphemeralDirs:             []sandbox.EphemeralDir{TmpDir()},
				AllowedHosts:              []string{"example.test"},
				CredentialPresets:         []string{"anthropic"},
				InstructionsFile:          "testtool/config/rules/AGENTS.md",
				InstructionsContainerPath: "$CONTAINER_HOME/.testtool/rules/AGENTS.md",
			},
		}
		assert.Equal(t, want, tool)
	})

	t.Run("no instructions leaves them unset", func(t *testing.T) {
		// Arrange
		noInstructions := cfg
		noInstructions.Instructions = ""

		// Act
		tool := FromConfig(noInstructions)

		// Assert
		assert.Empty(t, tool.Runtime.InstructionsFile)
		assert.Empty(t, tool.Runtime.InstructionsContainerPath)
	})

	t.Run("state without a name uses the tool's state dir", func(t *testing.T) {
		// Arrange
		unnamed := cfg
		unnamed.State = []agenticrc.ToolState{{Path: "$CONTAINER_HOME/.testtool"}}

		// Act
		tool := FromConfig(unnamed)

		// Assert
		assert.Contains(t, tool.Runtime.Mounts, "$TOOL_HOME/tools/testtool:$CONTAINER_HOME/.testtool")
		assert.Equal(t, "testtool/rules/AGENTS.md", tool.Runtime.InstructionsFile)
	})
}

func TestRegistry_SetFromConfig(t *testing.T) {
	// Arrange
	registry := testRegistry()
	custom := agenticrc.Tool{Name: "testtool"}
	builtin := agenticrc.Tool{Name: "claude"}

	// Act
	err := registry.SetFromConfig(custom, builtin)

	// Assert
	require.EqualError(t, err, `tool "claude" is built in and can't be redefined`)
	names := registry.Names()
	assert.Equal(t, []string{"claude", "copilot", "opencode", "testtool"}, names)
}
