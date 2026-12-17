package tools

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFromConfig(t *testing.T) {
	cfg := agenticrc.Tool{
		Name: "testtool",
		Install: agenticrc.ToolInstall{
			URL:            "https://example.test/install.sh",
			Checksum:       "test-checksum",
			Args:           []string{"--quiet"},
			After:          []string{"rm -rf /root/.cache"},
			PathDirs:       []string{".local/bin"},
			AsUser:         true,
			VersionCommand: "testtool --version",
		},
		Build: agenticrc.ToolBuild{
			Bases:       []string{"python"},
			AptPackages: []string{"ripgrep"},
			HomeDirs:    []string{".testtool"},
			Env: map[string]string{
				"TESTTOOL_B": "2",
				"TESTTOOL_A": "1",
			},
		},
		Run: agenticrc.ToolRun{
			AllowedHosts:      []string{"example.test"},
			CredentialPresets: []string{agenticrc.PresetAnthropic},
			State: []agenticrc.ToolState{
				{
					Name: "config",
					Path: "$CONTAINER_HOME/.testtool",
				},
			},
			Instructions: "$CONTAINER_HOME/.testtool/rules/AGENTS.md",
		},
	}

	t.Run("maps every field", func(t *testing.T) {
		// Act
		tool := FromConfig(cfg)

		// Assert
		want := Tool{
			Name:           "testtool",
			DefinitionHash: agentichome.CustomToolHash(cfg),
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
				PathDirs:    []string{"/home/testtool/.local/bin"},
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
		noInstructions.Run.Instructions = ""

		// Act
		tool := FromConfig(noInstructions)

		// Assert
		assert.Empty(t, tool.Runtime.InstructionsFile)
		assert.Empty(t, tool.Runtime.InstructionsContainerPath)
	})
}

func TestRegistry_CheckRedefined(t *testing.T) {
	registry := testRegistry()
	rc := &agenticrc.Config{Tools: []agenticrc.Tool{{Name: "claude"}, {Name: "testtool"}}}

	for _, tc := range []struct {
		name    string
		tool    string
		wantErr string
	}{
		{
			name:    "a redefined built-in tool",
			tool:    "claude",
			wantErr: `tool "claude" is built in and can't be redefined`,
		},
		{
			name: "another built-in tool",
			tool: "copilot",
		},
		{
			name: "the project's own tool",
			tool: "testtool",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			err := registry.CheckRedefined(rc, tc.tool)

			// Assert
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.EqualError(t, err, tc.wantErr)
		})
	}
}

func TestRegistry_CheckAllRedefined(t *testing.T) {
	// Arrange
	registry := testRegistry()
	rc := &agenticrc.Config{Tools: []agenticrc.Tool{{Name: "copilot"}, {Name: "testtool"}, {Name: "claude"}}}

	// Act
	err := registry.CheckAllRedefined(rc)

	// Assert
	want := "tool \"copilot\" is built in and can't be redefined\ntool \"claude\" is built in and can't be redefined"
	require.EqualError(t, err, want)
}

func TestRegistry_Defined(t *testing.T) {
	registry := testRegistry()
	require.NoError(t, registry.Know("stored"))
	custom := agenticrc.Tool{Name: "testtool"}
	rc := &agenticrc.Config{Tools: []agenticrc.Tool{{Name: "claude"}, custom}}

	for _, tc := range []struct {
		name        string
		tool        string
		want        Tool
		wantDefined *agenticrc.Tool
		wantOK      bool
	}{
		{
			name:   "the built-in tool wins over the project's",
			tool:   "claude",
			want:   Tool{Name: "claude"},
			wantOK: true,
		},
		{
			name:        "the project's tool comes with its definition",
			tool:        "testtool",
			want:        FromConfig(custom),
			wantDefined: &custom,
			wantOK:      true,
		},
		{name: "a stored tool the project doesn't define isn't found", tool: "stored"},
		{name: "an unknown tool isn't found", tool: "bogus"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			tool, defined, ok := registry.Defined(rc, tc.tool)

			// Assert
			assert.Equal(t, tc.wantOK, ok)
			assert.Equal(t, tc.want, tool)
			assert.Equal(t, tc.wantDefined, defined)
		})
	}
}

func TestRegistry_ProjectImageName(t *testing.T) {
	registry := testRegistry()
	rc := &agenticrc.Config{Tools: []agenticrc.Tool{{Name: "testtool"}}}

	for _, tc := range []struct {
		name    string
		tool    string
		want    string
		wantErr string
	}{
		{
			name: "a project's tool the registry doesn't know",
			tool: "testtool",
			want: "agentic-testtool",
		},
		{
			name: "a known tool",
			tool: "claude",
			want: "agentic-claude",
		},
		{
			name:    "refuses an unknown tool",
			tool:    "bogus",
			wantErr: `unknown tool "bogus", available: claude, copilot, opencode; build a project's own tool in that project first`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			image, err := registry.ProjectImageName(rc, "agentic", tc.tool)

			// Assert
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, image)
		})
	}
}
