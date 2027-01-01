package agentichome

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadConfig(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
		want    *Config
		wantErr string
	}{
		{
			name: "missing file is empty",
			want: &Config{},
		},
		{
			name:    "reads the settings next to $schema",
			content: `{"$schema":"https://example.test/schema.json","docker_context":"example","log_retention_days":7}`,
			want: &Config{
				DockerContext:    "example",
				LogRetentionDays: 7,
			},
		},
		{
			name:    "refuses an unknown key",
			content: `{"allowed_tool":["claude"]}`,
			wantErr: `parse %s: json: unknown field "allowed_tool"`,
		},
		{
			name:    "refuses an unknown marketplace key",
			content: `{"marketplaces":[{"name":"acme","url":"https://git.example.test/acme.git","tool":["claude"]}]}`,
			wantErr: `parse %s: json: unknown field "tool"`,
		},
		{
			name:    "refuses data after the object",
			content: `{"registry":"registry.example.test"} {}`,
			wantErr: "parse %s: invalid character '{' after top-level value",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			home := t.TempDir()
			path := ConfigFile(home)
			if tc.content != "" {
				require.NoError(t, os.WriteFile(path, []byte(tc.content), 0o600))
			}

			// Act
			cfg, err := LoadConfig(home)

			// Assert
			if tc.wantErr != "" {
				require.EqualError(t, err, fmt.Sprintf(tc.wantErr, path))
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, cfg)
		})
	}
}

func TestConfig_BlockedWorkspaceDirs(t *testing.T) {
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	abs := t.TempDir()

	for _, tc := range []struct {
		name    string
		paths   []string
		want    []string
		wantErr string
	}{
		{name: "not configured blocks nothing"},
		{
			name: "expands the home dir and keeps absolute paths",
			paths: []string{
				"~/private/",
				abs,
			},
			want: []string{
				filepath.Join(home, "private"),
				abs,
			},
		},
		{
			name:    "refuses a relative path",
			paths:   []string{"private"},
			wantErr: `blocked_workspaces path "private" must be absolute or start with ~`,
		},
		{
			name:    "refuses an empty path",
			paths:   []string{""},
			wantErr: `blocked_workspaces path "" must be absolute or start with ~`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			cfg := &Config{BlockedWorkspaces: tc.paths}

			// Act
			dirs, err := cfg.BlockedWorkspaceDirs()

			// Assert
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, dirs)
		})
	}
}

func TestConfigFile(t *testing.T) {
	// Act
	path := ConfigFile("/example.test/agentic")

	// Assert
	assert.Equal(t, filepath.Join("/example.test/agentic", "agentic.json"), path)
}

func TestCheckTool(t *testing.T) {
	for _, tc := range []struct {
		name    string
		config  string
		project agenticrc.ToolList
		wantErr string
	}{
		{
			name: "no agentic.json allows every tool",
		},
		{
			name:   "not configured allows every tool",
			config: `{"registry": "registry.example.test"}`,
		},
		{
			name:   "allows a listed tool",
			config: `{"allowed_tools": ["claude", "copilot"]}`,
		},
		{
			name:    "refuses an unlisted tool",
			config:  `{"allowed_tools": ["copilot"]}`,
			wantErr: "claude is not allowed on this machine: allowed_tools in %s allows only copilot",
		},
		{
			name:    "refuses a tool the project disallows",
			project: agenticrc.ToolList{"copilot"},
			wantErr: "claude is not allowed here: run.allowed_tools in /example.test/.agenticrc.toml allows only copilot",
		},
		{
			name:    "an unreadable agentic.json runs nothing",
			config:  `{"allowed_tools": `,
			wantErr: "parse %s: unexpected end of JSON input",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			home := t.TempDir()
			path := ConfigFile(home)
			if tc.config != "" {
				require.NoError(t, os.WriteFile(path, []byte(tc.config), 0o600))
			}
			rc := &agenticrc.Config{Run: agenticrc.Run{AllowedTools: tc.project}}
			layer := agenticrc.Layer{Path: "/example.test/.agenticrc.toml", Config: rc}
			project := agenticrc.Project{
				Layers: []agenticrc.Layer{layer},
				Config: rc,
			}

			// Act
			err := CheckTool(home, project, "claude")

			// Assert
			if tc.wantErr != "" {
				want := strings.ReplaceAll(tc.wantErr, "%s", path)
				require.EqualError(t, err, want)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestCliConfig_LogRetention(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  Config
		want time.Duration
	}{
		{
			name: "uses log_retention_days",
			cfg:  Config{LogRetentionDays: 7},
			want: 7 * 24 * time.Hour,
		},
		{
			name: "falls back to the default",
			cfg:  Config{},
			want: defaultLogRetentionDays * 24 * time.Hour,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			retention := tc.cfg.LogRetention()

			// Assert
			assert.Equal(t, tc.want, retention)
		})
	}
}

func TestCreateConfig(t *testing.T) {
	const existing = `{"registry":"registry.example.test"}`

	for _, tc := range []struct {
		name    string
		content string
		want    string
	}{
		{
			name: "creates a missing file without settings",
			want: `{"$schema":"` + configSchemaURL + `"}`,
		},
		{
			name:    "keeps an existing file",
			content: existing,
			want:    existing,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			toolHome := t.TempDir()
			path := ConfigFile(toolHome)
			if tc.content != "" {
				require.NoError(t, os.WriteFile(path, []byte(tc.content), 0o600))
			}

			// Act
			err := CreateConfig(toolHome)

			// Assert
			require.NoError(t, err)
			got, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.JSONEq(t, tc.want, string(got))
		})
	}
}

func TestCreateConfig_readOnlyHome(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs dir permissions that apply to the test user")
	}

	// Arrange
	toolHome := t.TempDir()
	require.NoError(t, os.Chmod(toolHome, 0o500))
	t.Cleanup(func() { _ = os.Chmod(toolHome, 0o700) })

	// Act
	err := CreateConfig(toolHome)

	// Assert
	require.NoError(t, err)
	assert.NoFileExists(t, ConfigFile(toolHome))
}

func TestConfig_AptRefresh(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  Config
		want time.Duration
	}{
		{
			name: "uses apt_refresh_days",
			cfg:  Config{AptRefreshDays: 14},
			want: 14 * 24 * time.Hour,
		},
		{
			name: "falls back to the default",
			want: defaultAptRefreshDays * 24 * time.Hour,
		},
		{
			name: "caps days that overflow a duration",
			cfg:  Config{AptRefreshDays: 999999},
			want: maxDays * 24 * time.Hour,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got := tc.cfg.AptRefresh()

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}
