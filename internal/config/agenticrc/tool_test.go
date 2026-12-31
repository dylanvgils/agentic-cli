package agenticrc

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc/agenticrctest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testChecksum is a well-formed SHA-256.
var testChecksum = strings.Repeat("a", 64)

// validTool returns a Tool that passes Validate.
func validTool() Tool {
	return Tool{
		Name: "testtool",
		Install: ToolInstall{
			URL:            "https://example.test/install.sh",
			Checksum:       testChecksum,
			VersionCommand: "testtool --version",
		},
		Build: ToolBuild{Env: map[string]string{"TESTTOOL_NO_UPDATE": "1"}},
		Run: ToolRun{
			State: []ToolState{
				{
					Name: "config",
					Path: "$CONTAINER_HOME/.testtool",
				},
			},
			Instructions: "$CONTAINER_HOME/.testtool/AGENTS.md",
		},
	}
}

func TestTool_Validate(t *testing.T) {
	for _, tc := range []struct {
		name    string
		change  func(*Tool)
		wantErr string
	}{
		{name: "valid tool passes", change: func(*Tool) {}},
		{name: "no instructions passes", change: func(tool *Tool) { tool.Run.Instructions = "" }},
		{
			name:    "name with a dash",
			change:  func(tool *Tool) { tool.Name = "test-tool" },
			wantErr: `invalid tool name "test-tool": use a lowercase letter, then up to 31 lowercase letters or digits`,
		},
		{
			name:    "name starting with a digit",
			change:  func(tool *Tool) { tool.Name = "1tool" },
			wantErr: `invalid tool name "1tool": use a lowercase letter, then up to 31 lowercase letters or digits`,
		},
		{
			name:    "reserved name",
			change:  func(tool *Tool) { tool.Name = "aqua" },
			wantErr: `tool name "aqua" is reserved by agentic`,
		},
		{
			name:    "name of a Debian user",
			change:  func(tool *Tool) { tool.Name = "mail" },
			wantErr: `tool name "mail" is reserved by Debian`,
		},
		{
			name:    "reserved name prefix",
			change:  func(tool *Tool) { tool.Name = "basetool" },
			wantErr: `tool name "basetool" is reserved by agentic`,
		},
		{
			name:    "http install url",
			change:  func(tool *Tool) { tool.Install.URL = "http://example.test/install.sh" },
			wantErr: `tool "testtool": install.url "http://example.test/install.sh" must be an https URL without query or special characters`,
		},
		{
			name:    "install url with a shell command",
			change:  func(tool *Tool) { tool.Install.URL = "https://example.test/a;sh" },
			wantErr: `tool "testtool": install.url "https://example.test/a;sh" must be an https URL without query or special characters`,
		},
		{
			name:    "newline in a value",
			change:  func(tool *Tool) { tool.Build.AptPackages = []string{"git\nRUN true"} },
			wantErr: `tool "testtool": value "git\nRUN true" has unprintable characters`,
		},
		{
			name:    "short checksum",
			change:  func(tool *Tool) { tool.Install.Checksum = "abc" },
			wantErr: `tool "testtool": install.checksum must be the script's SHA-256 in lowercase hex`,
		},
		{
			name:    "no version command",
			change:  func(tool *Tool) { tool.Install.VersionCommand = " " },
			wantErr: `tool "testtool": install.version_command must not be empty`,
		},
		{
			name:   "nested home dir passes",
			change: func(tool *Tool) { tool.Build.HomeDirs = []string{".config/testtool"} },
		},
		{
			name:    "home dir with a shell command",
			change:  func(tool *Tool) { tool.Build.HomeDirs = []string{".x; true"} },
			wantErr: `tool "testtool": build.home_dirs entry ".x; true" must be a clean relative path without special characters`,
		},
		{
			name:    "home dir climbing out of the home",
			change:  func(tool *Tool) { tool.Build.HomeDirs = []string{"../x"} },
			wantErr: `tool "testtool": build.home_dirs entry "../x" must be a clean relative path without special characters`,
		},
		{
			name:   "path dir in the home passes",
			change: func(tool *Tool) { tool.Install.PathDirs = []string{".local/bin"} },
		},
		{
			name:    "path dir climbing out of the home",
			change:  func(tool *Tool) { tool.Install.PathDirs = []string{"../bin"} },
			wantErr: `tool "testtool": install.path_dirs entry "../bin" must be a clean relative path without special characters`,
		},
		{
			name:    "bad env key",
			change:  func(tool *Tool) { tool.Build.Env = map[string]string{"A-B": "1"} },
			wantErr: `tool "testtool": build.env key "A-B" is not a valid variable name`,
		},
		{
			name:    "env key agentic manages",
			change:  func(tool *Tool) { tool.Build.Env = map[string]string{"TOOL_HOME": "/x"} },
			wantErr: `tool "testtool": build.env key "TOOL_HOME" is managed by agentic and cannot be set`,
		},
		{
			name: "state name escaping the state dir",
			change: func(tool *Tool) {
				tool.Run.State[0].Name = ".."
				tool.Run.Instructions = ""
			},
			wantErr: `tool "testtool": run.state name ".." must match ^[a-z0-9][a-z0-9_-]*$`,
		},
		{
			name: "state path outside the container home",
			change: func(tool *Tool) {
				tool.Run.State[0].Path = "/etc"
				tool.Run.Instructions = ""
			},
			wantErr: `tool "testtool": run.state "config": path "/etc" must be a clean path under $CONTAINER_HOME/ without ':' or '\'`,
		},
		{
			name: "state path climbing out of the container home",
			change: func(tool *Tool) {
				tool.Run.State[0].Path = "$CONTAINER_HOME/../etc"
				tool.Run.Instructions = ""
			},
			wantErr: `tool "testtool": run.state "config": path "$CONTAINER_HOME/../etc" must be a clean path under $CONTAINER_HOME/ without ':' or '\'`,
		},
		{
			name: "absolute state path after the prefix",
			change: func(tool *Tool) {
				tool.Run.State[0].Path = "$CONTAINER_HOME//etc"
				tool.Run.Instructions = ""
			},
			wantErr: `tool "testtool": run.state "config": path "$CONTAINER_HOME//etc" must be a clean path under $CONTAINER_HOME/ without ':' or '\'`,
		},
		{
			name: "state path with mount options",
			change: func(tool *Tool) {
				tool.Run.State[0].Path = "$CONTAINER_HOME/.testtool:ro"
				tool.Run.Instructions = ""
			},
			wantErr: `tool "testtool": run.state "config": path "$CONTAINER_HOME/.testtool:ro" must be a clean path under $CONTAINER_HOME/ without ':' or '\'`,
		},
		{
			name:    "state name used twice",
			change:  func(tool *Tool) { tool.Run.State = append(tool.Run.State, tool.Run.State[0]) },
			wantErr: `tool "testtool": run.state name "config" is used twice`,
		},
		{
			name: "state path used twice",
			change: func(tool *Tool) {
				again := ToolState{Name: "again", Path: tool.Run.State[0].Path}
				tool.Run.State = append(tool.Run.State, again)
			},
			wantErr: `tool "testtool": run.state path "$CONTAINER_HOME/.testtool" is used twice`,
		},
		{
			name: "every kind of allowed host passes",
			change: func(tool *Tool) {
				tool.Run.AllowedHosts = []string{"API.example.test.", "127.0.0.1", ".example.test", "*.example.test"}
			},
		},
		{
			name:    "allowed host as a url",
			change:  func(tool *Tool) { tool.Run.AllowedHosts = []string{"https://api.example.test/v1"} },
			wantErr: `tool "testtool": run.allowed_hosts entry "https://api.example.test/v1" must be a hostname, an IP, .example.com or *.example.com`,
		},
		{
			name:   "known credential preset passes",
			change: func(tool *Tool) { tool.Run.CredentialPresets = []string{PresetAnthropic} },
		},
		{
			name:    "unknown credential preset",
			change:  func(tool *Tool) { tool.Run.CredentialPresets = []string{"antropic"} },
			wantErr: `tool "testtool": unknown run.credential_presets entry "antropic" (valid: anthropic, copilot, docker-registry, github, openai, openrouter)`,
		},
		{
			name:    "instructions outside the state paths",
			change:  func(tool *Tool) { tool.Run.Instructions = "$CONTAINER_HOME/AGENTS.md" },
			wantErr: `tool "testtool": run.instructions "$CONTAINER_HOME/AGENTS.md" must be a clean path inside one of the run.state paths`,
		},
		{
			name: "instructions climbing out of the state path on Windows",
			change: func(tool *Tool) {
				tool.Run.State[0].Path = "$CONTAINER_HOME/.testtool"
				tool.Run.Instructions = `$CONTAINER_HOME/.testtool/..\..\AGENTS.md`
			},
			wantErr: `tool "testtool": run.instructions "$CONTAINER_HOME/.testtool/..\\..\\AGENTS.md" must be a clean path inside one of the run.state paths`,
		},
		{
			name: "instructions climbing out of the state path",
			change: func(tool *Tool) {
				tool.Run.State[0].Path = "$CONTAINER_HOME/.testtool"
				tool.Run.Instructions = "$CONTAINER_HOME/.testtool/../../AGENTS.md"
			},
			wantErr: `tool "testtool": run.instructions "$CONTAINER_HOME/.testtool/../../AGENTS.md" must be a clean path inside one of the run.state paths`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			tool := validTool()
			tc.change(&tool)

			// Act
			err := tool.Validate()

			// Assert
			if tc.wantErr == "" {
				require.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.wantErr)
			}
		})
	}
}

func TestTool_InstructionsState(t *testing.T) {
	for _, tc := range []struct {
		name         string
		instructions string
		wantState    string
		wantRel      string
		wantOK       bool
	}{
		{
			name:         "file inside a state path",
			instructions: "$CONTAINER_HOME/.testtool/sub/AGENTS.md",
			wantState:    "config",
			wantRel:      "sub/AGENTS.md",
			wantOK:       true,
		},
		{
			name:         "file inside nested state paths",
			instructions: "$CONTAINER_HOME/.testtool/nested/AGENTS.md",
			wantState:    "nested",
			wantRel:      "AGENTS.md",
			wantOK:       true,
		},
		{name: "the state path itself", instructions: "$CONTAINER_HOME/.testtool"},
		{name: "a sibling with the same prefix", instructions: "$CONTAINER_HOME/.testtoolx/AGENTS.md"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			tool := validTool()
			tool.Run.Instructions = tc.instructions
			nested := ToolState{
				Name: "nested",
				Path: "$CONTAINER_HOME/.testtool/nested",
			}
			tool.Run.State = append(tool.Run.State, nested)

			// Act
			state, rel, ok := tool.InstructionsState()

			// Assert
			assert.Equal(t, tc.wantOK, ok)
			assert.Equal(t, tc.wantRel, rel)
			assert.Equal(t, tc.wantState, state.Name)
		})
	}
}

func Test_Tool_textValues(t *testing.T) {
	t.Run("returns each text except the name and install url", func(t *testing.T) {
		// Arrange
		tool := Tool{
			Name: "testtool",
			Install: ToolInstall{
				URL:            "https://example.test/install.sh",
				Checksum:       "checksum",
				Args:           []string{"arg"},
				After:          []string{"after"},
				PathDirs:       []string{"path-dir"},
				VersionCommand: "version",
			},
			Build: ToolBuild{
				Bases:       []string{"base"},
				AptPackages: []string{"package"},
				HomeDirs:    []string{"home-dir"},
				Env:         map[string]string{"env-key": "env-value"},
			},
			Run: ToolRun{
				AllowedHosts:      []string{"host"},
				CredentialPresets: []string{"preset"},
				State: []ToolState{
					{
						Name: "state-name",
						Path: "state-path",
					},
				},
				Instructions: "instructions",
			},
		}

		// Act
		values := tool.textValues()

		// Assert
		want := []string{
			"checksum",
			"version",
			"instructions",
			"arg",
			"after",
			"path-dir",
			"base",
			"package",
			"home-dir",
			"host",
			"preset",
			"env-key",
			"env-value",
			"state-name",
			"state-path",
		}
		assert.Equal(t, want, values)
	})

	t.Run("covers every key of a tool file", func(t *testing.T) {
		// Arrange
		const text = "test-value"
		tool := agenticrctest.Filled[Tool](text)
		tool.Name = ""
		tool.Install.URL = ""

		encoded, err := json.Marshal(tool)
		require.NoError(t, err)

		want := strings.Count(string(encoded), text)

		// Act
		values := tool.textValues()

		// Assert
		result := strings.Count(strings.Join(values, "\n"), text)
		assert.Equal(t, want, result, "textValues misses a key, so it skips the control character check")
	})
}
