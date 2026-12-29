package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc/agenticrctest"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testChecksum = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func Test_describeTool(t *testing.T) {
	for _, tc := range []struct {
		name string
		tool agenticrc.Tool
		want []string
	}{
		{
			name: "minimal tool shows its build time lines",
			tool: testTool("example"),
			want: []string{
				"example",
				"  build time:",
				"    script https://example.test/install.sh (as root)",
				"    sha256 " + testChecksum,
				"    version example --version",
				"  credentials:",
				"    also gets the github and docker-registry credentials and any without a preset, unless their tools key leaves it out",
			},
		},
		{
			name: "full tool groups its keys by effect",
			tool: fullTestTool(),
			want: []string{
				"example",
				"  build time:",
				"    script https://example.test/install.sh (as user)",
				"    sha256 " + testChecksum,
				"    version example --version",
				"    args:",
				"      --yes",
				"      two words",
				"    after:",
				"      example setup",
				`      "true\x1b[2K\r"`,
				"    path dirs:",
				"      .local/bin",
				"    bases:",
				"      node",
				"    apt packages:",
				"      ripgrep",
				"    home dirs:",
				"      .example",
				"    env:",
				"      EXAMPLE = 1",
				"  network:",
				"    api.example.test",
				"  credentials:",
				"    openrouter",
				"    also gets the github and docker-registry credentials and any without a preset, unless their tools key leaves it out",
				"  host files:",
				"    data -> $CONTAINER_HOME/.example",
				"    instructions:",
				"      $CONTAINER_HOME/.example/AGENTS.md",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			lines := describeTool(tc.tool)

			// Assert
			assert.Equal(t, tc.want, lines)
		})
	}
}

func Test_describeTool_everyKey(t *testing.T) {
	tool := agenticrctest.Filled[agenticrc.Tool]("x")
	full := describeTool(tool)

	for key := range agenticrctest.Leaves(&tool) {
		t.Run(key, func(t *testing.T) {
			// Arrange
			changed := agenticrctest.Filled[agenticrc.Tool]("x")
			leaf := agenticrctest.Leaves(&changed)[key]
			leaf.SetZero()

			// Act
			lines := describeTool(changed)

			// Assert
			assert.NotEqual(t, full, lines, "the approval prompt must show every tool file key")
		})
	}
}

func Test_diffTools(t *testing.T) {
	withHosts := func(hosts ...string) agenticrc.Tool {
		tool := testTool("example")
		tool.Run.AllowedHosts = hosts
		return tool
	}
	withApt := testTool("example")
	withApt.Build.AptPackages = []string{"ripgrep"}
	withArgs := func(args ...string) agenticrc.Tool {
		tool := testTool("example")
		tool.Install.Args = args
		return tool
	}

	for _, tc := range []struct {
		name     string
		oldTools []agenticrc.Tool
		newTools []agenticrc.Tool
		want     []valueLine
	}{
		{
			name:     "added tool shows every line as added",
			newTools: []agenticrc.Tool{testTool("example")},
			want: []valueLine{
				{lineAdded, "+ example"},
				{lineAdded, "    build time:"},
				{lineAdded, "      script https://example.test/install.sh (as root)"},
				{lineAdded, "      sha256 " + testChecksum},
				{lineAdded, "      version example --version"},
				{lineAdded, "    credentials:"},
				{lineAdded, "      also gets the github and docker-registry credentials and any without a preset, unless their tools key leaves it out"},
			},
		},
		{
			name:     "removed tool shows its name",
			oldTools: []agenticrc.Tool{testTool("example"), testTool("other")},
			newTools: []agenticrc.Tool{testTool("other")},
			want: []valueLine{
				{lineRemoved, "- example"},
				{lineUnchanged, "(1 unchanged)"},
			},
		},
		{
			name:     "changed tool shows only its changed lines",
			oldTools: []agenticrc.Tool{withHosts("a.example.test", "b.example.test")},
			newTools: []agenticrc.Tool{withHosts("a.example.test", "c.example.test")},
			want: []valueLine{
				{lineValue, "  example"},
				{lineValue, "    network:"},
				{lineAdded, "      + c.example.test"},
				{lineRemoved, "      - b.example.test"},
				{lineUnchanged, "    (4 unchanged)"},
			},
		},
		{
			name:     "changed list key shows its group and label",
			oldTools: []agenticrc.Tool{testTool("example")},
			newTools: []agenticrc.Tool{withApt},
			want: []valueLine{
				{lineValue, "  example"},
				{lineValue, "    build time:"},
				{lineValue, "      apt packages:"},
				{lineAdded, "        + ripgrep"},
				{lineUnchanged, "    (3 unchanged)"},
			},
		},
		{
			name:     "group only the old tool has shows its lines as removed",
			oldTools: []agenticrc.Tool{withHosts("a.example.test")},
			newTools: []agenticrc.Tool{testTool("example")},
			want: []valueLine{
				{lineValue, "  example"},
				{lineValue, "    network:"},
				{lineRemoved, "      - a.example.test"},
				{lineUnchanged, "    (3 unchanged)"},
			},
		},
		{
			name:     "emptied key shows in its own place",
			oldTools: []agenticrc.Tool{withApt},
			newTools: []agenticrc.Tool{withHosts("a.example.test")},
			want: []valueLine{
				{lineValue, "  example"},
				{lineValue, "    build time:"},
				{lineValue, "      apt packages:"},
				{lineRemoved, "        - ripgrep"},
				{lineValue, "    network:"},
				{lineAdded, "      + a.example.test"},
				{lineUnchanged, "    (3 unchanged)"},
			},
		},
		{
			name:     "new order shows next to an added line",
			oldTools: []agenticrc.Tool{withArgs("a", "b")},
			newTools: []agenticrc.Tool{withArgs("b", "a", "c")},
			want: []valueLine{
				{lineValue, "  example"},
				{lineValue, "    build time:"},
				{lineValue, "      args:"},
				{lineAdded, "        + c"},
				{lineValue, "        order changed"},
				{lineUnchanged, "    (5 unchanged)"},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			lines := diffTools(tc.oldTools, tc.newTools)

			// Assert
			assert.Equal(t, tc.want, lines)
		})
	}
}

func Test_reusedToolWarnings(t *testing.T) {
	const (
		dataWarning  = "example gets the data saved by the example you used before, logins included"
		otherWarning = "example differs from the example you built before"
	)
	example := testTool("example")
	other := testTool("example")
	other.Install.URL = "https://example.test/other.sh"

	for _, tc := range []struct {
		name     string
		data     bool
		stored   []agenticrc.Tool
		approved any
		want     []string
	}{
		{name: "unused name"},
		{
			name: "name with saved data",
			data: true,
			want: []string{dataWarning},
		},
		{
			name:   "name stored with this definition",
			stored: []agenticrc.Tool{example},
		},
		{
			name:   "name stored with another definition",
			data:   true,
			stored: []agenticrc.Tool{other},
			want:   []string{dataWarning, otherWarning},
		},
		{
			name:   "name stored with this definition and another",
			stored: []agenticrc.Tool{example, other},
		},
		{
			name:     "another tool was approved for this layer",
			data:     true,
			approved: []agenticrc.Tool{testTool("second")},
			want:     []string{dataWarning},
		},
		{
			name:     "already approved for this layer",
			data:     true,
			stored:   []agenticrc.Tool{other},
			approved: []agenticrc.Tool{other},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			home := t.TempDir()
			if tc.data {
				require.NoError(t, os.MkdirAll(filepath.Join(home, tools.ToolsDirName, "example"), 0o700))
			}
			for _, tool := range tc.stored {
				require.NoError(t, agentichome.SaveCustomTool(home, tool))
			}
			setting := agenticrc.GuardedSetting{
				Key:      "tools",
				Value:    []agenticrc.Tool{example},
				Approved: tc.approved,
			}

			// Act
			warnings := reusedToolWarnings(setting, home)

			// Assert
			assert.Equal(t, tc.want, warnings)
		})
	}
}

// testTool returns a tool with only the required fields set.
func testTool(name string) agenticrc.Tool {
	return agenticrc.Tool{
		Name: name,
		Install: agenticrc.ToolInstall{
			URL:            "https://example.test/install.sh",
			Checksum:       testChecksum,
			VersionCommand: name + " --version",
		},
	}
}

// fullTestTool returns a tool with every field set.
func fullTestTool() agenticrc.Tool {
	tool := testTool("example")
	tool.Install.Args = []string{"--yes", "two words"}
	tool.Install.After = []string{"example setup", "true\x1b[2K\r"}
	tool.Install.PathDirs = []string{".local/bin"}
	tool.Install.AsUser = true
	tool.Build = agenticrc.ToolBuild{
		Bases:       []string{"node"},
		AptPackages: []string{"ripgrep"},
		HomeDirs:    []string{".example"},
		Env:         map[string]string{"EXAMPLE": "1"},
	}
	tool.Run = agenticrc.ToolRun{
		AllowedHosts:      []string{"api.example.test"},
		CredentialPresets: []string{"openrouter"},
		State: []agenticrc.ToolState{
			{
				Name: "data",
				Path: "$CONTAINER_HOME/.example",
			},
		},
		Instructions: "$CONTAINER_HOME/.example/AGENTS.md",
	}
	return tool
}
