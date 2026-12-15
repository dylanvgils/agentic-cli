package agenticrc

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testChecksum is a well-formed SHA-256.
var testChecksum = strings.Repeat("a", 64)

// validTool returns a Tool that passes Validate.
func validTool() Tool {
	return Tool{
		Name:            "testtool",
		InstallURL:      "https://example.test/install.sh",
		InstallChecksum: testChecksum,
		VersionCommand:  "testtool --version",
		Env:             map[string]string{"TESTTOOL_NO_UPDATE": "1"},
		State: []ToolState{
			{
				Name: "config",
				Path: "$CONTAINER_HOME/.testtool",
			},
		},
		Instructions: "$CONTAINER_HOME/.testtool/AGENTS.md",
	}
}

func TestTool_Validate(t *testing.T) {
	for _, tc := range []struct {
		name    string
		change  func(*Tool)
		wantErr string
	}{
		{name: "valid tool passes", change: func(*Tool) {}},
		{name: "no instructions passes", change: func(tool *Tool) { tool.Instructions = "" }},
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
			change:  func(tool *Tool) { tool.Name = "root" },
			wantErr: `tool name "root" is reserved by agentic`,
		},
		{
			name:    "reserved name prefix",
			change:  func(tool *Tool) { tool.Name = "basetool" },
			wantErr: `tool name "basetool" is reserved by agentic`,
		},
		{
			name:    "http install url",
			change:  func(tool *Tool) { tool.InstallURL = "http://example.test/install.sh" },
			wantErr: `tool "testtool": install_url "http://example.test/install.sh" must be an https URL without query or special characters`,
		},
		{
			name:    "install url with a shell command",
			change:  func(tool *Tool) { tool.InstallURL = "https://example.test/a;sh" },
			wantErr: `tool "testtool": install_url "https://example.test/a;sh" must be an https URL without query or special characters`,
		},
		{
			name:    "newline in a value",
			change:  func(tool *Tool) { tool.AptPackages = []string{"git\nRUN true"} },
			wantErr: `tool "testtool": value "git\nRUN true" has unprintable characters`,
		},
		{
			name:    "short checksum",
			change:  func(tool *Tool) { tool.InstallChecksum = "abc" },
			wantErr: `tool "testtool": install_checksum must be the script's SHA-256 in lowercase hex`,
		},
		{
			name:    "no version command",
			change:  func(tool *Tool) { tool.VersionCommand = " " },
			wantErr: `tool "testtool": version_command must not be empty`,
		},
		{
			name:    "bad env key",
			change:  func(tool *Tool) { tool.Env = map[string]string{"A-B": "1"} },
			wantErr: `tool "testtool": env key "A-B" is not a valid variable name`,
		},
		{
			name: "state name escaping the state dir",
			change: func(tool *Tool) {
				tool.State[0].Name = ".."
				tool.Instructions = ""
			},
			wantErr: `tool "testtool": state name ".." must match ^[a-z0-9][a-z0-9_-]*$`,
		},
		{
			name: "state path outside the container home",
			change: func(tool *Tool) {
				tool.State[0].Path = "/etc"
				tool.Instructions = ""
			},
			wantErr: `tool "testtool": state "config": path "/etc" must be a clean path under $CONTAINER_HOME/ without ':'`,
		},
		{
			name: "state path climbing out of the container home",
			change: func(tool *Tool) {
				tool.State[0].Path = "$CONTAINER_HOME/../etc"
				tool.Instructions = ""
			},
			wantErr: `tool "testtool": state "config": path "$CONTAINER_HOME/../etc" must be a clean path under $CONTAINER_HOME/ without ':'`,
		},
		{
			name: "absolute state path after the prefix",
			change: func(tool *Tool) {
				tool.State[0].Path = "$CONTAINER_HOME//etc"
				tool.Instructions = ""
			},
			wantErr: `tool "testtool": state "config": path "$CONTAINER_HOME//etc" must be a clean path under $CONTAINER_HOME/ without ':'`,
		},
		{
			name: "state path with mount options",
			change: func(tool *Tool) {
				tool.State[0].Path = "$CONTAINER_HOME/.testtool:ro"
				tool.Instructions = ""
			},
			wantErr: `tool "testtool": state "config": path "$CONTAINER_HOME/.testtool:ro" must be a clean path under $CONTAINER_HOME/ without ':'`,
		},
		{
			name:    "state name used twice",
			change:  func(tool *Tool) { tool.State = append(tool.State, tool.State[0]) },
			wantErr: `tool "testtool": state name "config" is used twice`,
		},
		{
			name:    "instructions outside the state paths",
			change:  func(tool *Tool) { tool.Instructions = "$CONTAINER_HOME/AGENTS.md" },
			wantErr: `tool "testtool": instructions "$CONTAINER_HOME/AGENTS.md" must be a clean path inside one of the state paths`,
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
		wantRel      string
		wantOK       bool
	}{
		{
			name:         "file inside a state path",
			instructions: "$CONTAINER_HOME/.testtool/sub/AGENTS.md",
			wantRel:      "sub/AGENTS.md",
			wantOK:       true,
		},
		{name: "the state path itself", instructions: "$CONTAINER_HOME/.testtool"},
		{name: "a sibling with the same prefix", instructions: "$CONTAINER_HOME/.testtoolx/AGENTS.md"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			tool := validTool()
			tool.Instructions = tc.instructions

			// Act
			state, rel, ok := tool.InstructionsState()

			// Assert
			assert.Equal(t, tc.wantOK, ok)
			assert.Equal(t, tc.wantRel, rel)
			if tc.wantOK {
				assert.Equal(t, "config", state.Name)
			}
		})
	}
}

func Test_Tool_textValues(t *testing.T) {
	// Arrange
	tool := Tool{
		Name:              "testtool",
		InstallURL:        "https://example.test/install.sh",
		InstallChecksum:   "checksum",
		InstallArgs:       []string{"arg"},
		InstallAfter:      []string{"after"},
		VersionCommand:    "version",
		Bases:             []string{"base"},
		AptPackages:       []string{"package"},
		HomeDirs:          []string{"home-dir"},
		Env:               map[string]string{"env-key": "env-value"},
		AllowedHosts:      []string{"host"},
		CredentialPresets: []string{"preset"},
		State: []ToolState{
			{
				Name: "state-name",
				Path: "state-path",
			},
		},
		Instructions: "instructions",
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
}
