package agenticrc

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfig_MarketplacesFor(t *testing.T) {
	t.Run("no tools filter matches every tool", func(t *testing.T) {
		// Arrange
		rc := &Config{Marketplaces: []Marketplace{{Name: "acme", URL: "git@example.com:acme.git"}}}

		// Act
		result := rc.MarketplacesFor("claude")

		// Assert
		assert.Equal(t, []Marketplace{{Name: "acme", URL: "git@example.com:acme.git"}}, result)
	})

	t.Run("tools filter matches only listed tools", func(t *testing.T) {
		// Arrange
		rc := &Config{Marketplaces: []Marketplace{
			{Name: "claude-only", URL: "git@example.com:c.git", Tools: []string{"claude"}},
			{Name: "copilot-only", URL: "git@example.com:p.git", Tools: []string{"copilot"}},
		}}

		// Act
		result := rc.MarketplacesFor("claude")

		// Assert
		assert.Equal(t, []Marketplace{{Name: "claude-only", URL: "git@example.com:c.git", Tools: []string{"claude"}}}, result)
	})
}

func TestToolList_Allows(t *testing.T) {
	for _, tc := range []struct {
		name  string
		tools ToolList
		want  bool
	}{
		{
			name: "empty allows every tool",
			want: true,
		},
		{
			name: "allows a listed tool",
			tools: ToolList{
				"codex",
				"claude",
			},
			want: true,
		},
		{
			name:  "refuses an unlisted tool",
			tools: ToolList{"codex"},
			want:  false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := tc.tools.Allows("claude")

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func TestToolList_Filter(t *testing.T) {
	// Arrange
	allowed := ToolList{"claude", "codex"}

	// Act
	result := allowed.Filter([]string{"codex", "copilot", "claude"})

	// Assert
	assert.Equal(t, []string{"codex", "claude"}, result)
}

func TestProject_CheckTool(t *testing.T) {
	for _, tc := range []struct {
		name    string
		outer   []string
		inner   []string
		merged  []string
		wantErr string
	}{
		{
			name: "not configured allows every tool",
		},
		{
			name:   "allows a listed tool",
			outer:  []string{"claude", "codex"},
			inner:  []string{"claude"},
			merged: []string{"claude"},
		},
		{
			name:    "names the innermost file that refuses the tool",
			outer:   []string{"claude", "codex"},
			inner:   []string{"codex"},
			merged:  []string{"codex"},
			wantErr: "claude is not allowed here: run.allowed_tools in /example.test/inner/.toml allows only codex",
		},
		{
			name:    "an outer file refuses the tool for its whole tree",
			outer:   []string{"codex", "copilot"},
			merged:  []string{"codex", "copilot"},
			wantErr: "claude is not allowed here: run.allowed_tools in /example.test/.toml allows only codex, copilot",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			outer := &Config{Run: Run{AllowedTools: tc.outer}}
			inner := &Config{Run: Run{AllowedTools: tc.inner}}
			merged := &Config{Run: Run{AllowedTools: tc.merged}}
			project := Project{
				Layers: []Layer{
					{Path: "/example.test/.toml", Config: outer},
					{Path: "/example.test/inner/.toml", Config: inner},
				},
				Config: merged,
			}

			// Act
			err := project.CheckTool("claude")

			// Assert
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestConfig_WithCredentialsFor(t *testing.T) {
	presets := []string{"anthropic"}

	for _, tc := range []struct {
		name string
		cred Credential
		want bool
	}{
		{
			name: "keeps a preset the tool uses",
			cred: Credential{Preset: "anthropic"},
			want: true,
		},
		{
			name: "drops a preset the tool doesn't use",
			cred: Credential{Preset: "openrouter"},
		},
		{
			name: "keeps github for every tool",
			cred: Credential{Preset: "github"},
			want: true,
		},
		{
			name: "keeps docker-registry for every tool",
			cred: Credential{Preset: "docker-registry"},
			want: true,
		},
		{
			name: "keeps an entry without a preset for every tool",
			cred: Credential{Hosts: []string{"api.example.test"}},
			want: true,
		},
		{
			name: "keeps an entry listing the tool, whatever its preset",
			cred: Credential{Preset: "openrouter", Tools: []string{"opencode", "claude"}},
			want: true,
		},
		{
			name: "drops an entry not listing the tool, even with a preset it uses",
			cred: Credential{Preset: "anthropic", Tools: []string{"opencode"}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			rc := &Config{Namespace: "example"}
			rc.Run.Proxy.Credentials = []Credential{tc.cred}

			// Act
			scoped := rc.WithCredentialsFor("claude", presets)

			// Assert
			assert.Equal(t, "example", scoped.Namespace)
			assert.Equal(t, tc.want, len(scoped.Run.Proxy.Credentials) == 1)
			assert.Len(t, rc.Run.Proxy.Credentials, 1)
		})
	}
}

func TestCredential_PullOnly(t *testing.T) {
	for _, tc := range []struct {
		name string
		cred Credential
		want bool
	}{
		{
			name: "a registry login by default",
			cred: Credential{Preset: PresetDockerRegistry},
			want: true,
		},
		{
			name: "not a registry login with push",
			cred: Credential{Preset: PresetDockerRegistry, Push: true},
		},
		{
			name: "not another preset",
			cred: Credential{Preset: PresetGitHub},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got := tc.cred.PullOnly()

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestCredential_unsetPushKeepsApprovals(t *testing.T) {
	// Arrange
	cred := Credential{Preset: PresetDockerRegistry}

	// Act
	data, err := json.Marshal(cred)

	// Assert
	require.NoError(t, err)
	assert.NotContains(t, string(data), "Push")
}

func TestConfig_WithActiveCredentials(t *testing.T) {
	github := Credential{Preset: "github"}
	registry := Credential{Preset: "docker-registry", Host: "registry.example.test"}

	for _, tc := range []struct {
		name string
		dind bool
		want []Credential
	}{
		{
			name: "keeps registry logins with dind",
			dind: true,
			want: []Credential{github, registry},
		},
		{
			name: "drops registry logins without dind",
			want: []Credential{github},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			rc := &Config{}
			rc.Run.Proxy.Credentials = []Credential{github, registry}

			// Act
			active := rc.WithActiveCredentials(tc.dind)

			// Assert
			assert.Equal(t, tc.want, active.Run.Proxy.Credentials)
			assert.Equal(t, []Credential{github, registry}, rc.Run.Proxy.Credentials)
		})
	}
}

func TestParse(t *testing.T) {
	t.Run("parses every key without expanding paths", func(t *testing.T) {
		// Arrange
		content := `
root = true
namespace = "myproject"

[build]
apt_packages = ["make", "gcc"]
bases = ["java", "dotnet"]

[build.versions]
node = "22"
java = "17"

[[build.custom_installs]]
name = "helm"
run = ["curl -fsSL https://get.helm.sh -o /tmp/get-helm.sh", "bash /tmp/get-helm.sh"]

[run]
mounts = ["~/.cache:/cache", "$HOME/.m2:/m2"]
runtime = "microsandbox"
pids_limit = "512"
cpus = "2"
memory = "2g"

[run.args]
copilot = ["--disable-client-telemetry"]

[run.dind]
pids_limit = "2048"
cpus = "4"
memory = "8g"

[run.proxy]
mode = "monitor"
integrations = ["maven"]

[[run.proxy.credentials]]
preset = "example"
secret = "~/.example/secret"

[[run.proxy.credentials]]
hosts = ["api.example.test"]
header = "Authorization"
env = ["EXAMPLE_TOKEN"]
secret = "/example/secret"

[[run.proxy.allowed_paths]]
host = "raw.example.test"
paths = ["/org/repo/**", "/org/*/README.md"]

[run.instructions]
enabled = false
custom = "Always run go test before finishing."

[[marketplaces]]
name = "acme"
url = "git@example.com:acme.git"
tools = ["claude"]

[[marketplaces]]
name = "shared"
url = "git@example.com:shared.git"
`
		disabled := false

		// Act
		rc, err := Parse(testRCPath, []byte(content))

		// Assert
		require.NoError(t, err)
		assert.Equal(t, &Config{
			Root:      true,
			Namespace: "myproject",
			Build: Build{
				AptPackages: []string{"make", "gcc"},
				Bases:       []string{"java", "dotnet"},
				Versions:    map[string]string{"node": "22", "java": "17"},
				CustomInstalls: []CustomInstall{
					{Name: "helm", Run: []string{"curl -fsSL https://get.helm.sh -o /tmp/get-helm.sh", "bash /tmp/get-helm.sh"}},
				},
			},
			Run: Run{
				Mounts:  []string{"~/.cache:/cache", "$HOME/.m2:/m2"},
				Args:    map[string][]string{"copilot": {"--disable-client-telemetry"}},
				Runtime: "microsandbox",
				Limits:  Limits{PidsLimit: "512", CPUs: "2", Memory: "2g"},
				Dind:    Dind{Limits: Limits{PidsLimit: "2048", CPUs: "4", Memory: "8g"}},
				Proxy: Proxy{
					Mode:         ModeMonitor,
					Integrations: []string{"maven"},
					Credentials: []Credential{
						{Preset: "example", Secret: "~/.example/secret"},
						{
							Hosts:  []string{"api.example.test"},
							Header: "Authorization",
							Env:    []string{"EXAMPLE_TOKEN"},
							Secret: "/example/secret",
						},
					},
					AllowedPaths: []AllowedPath{{Host: "raw.example.test", Paths: []string{"/org/repo/**", "/org/*/README.md"}}},
				},
				Instructions: Instructions{Enabled: &disabled, Custom: "Always run go test before finishing."},
			},
			Marketplaces: []Marketplace{
				{Name: "acme", URL: "git@example.com:acme.git", Tools: []string{"claude"}},
				{Name: "shared", URL: "git@example.com:shared.git"},
			},
		}, rc)
	})

	t.Run("empty", func(t *testing.T) {
		// Act
		rc, err := Parse(testRCPath, nil)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, &Config{}, rc)
	})

	for _, tc := range []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "unknown key",
			content: "unknown = \"foo\"\ncpus = \"4\"\n",
			want:    "unknown keys: [unknown cpus]",
		},
		{
			name:    "invalid value",
			content: "[run.dind]\npids_limit = \"-1\"\n",
			want:    `[run.dind] pids_limit "-1": must be a positive whole number`,
		},
		{
			name:    "syntax error",
			content: "[[[",
			want:    "toml: line 1: ",
		},
	} {
		t.Run(tc.name+" returns error with path", func(t *testing.T) {
			// Act
			_, err := Parse(testRCPath, []byte(tc.content))

			// Assert
			require.ErrorContains(t, err, testRCPath+": "+tc.want)
		})
	}
}

func TestLoad(t *testing.T) {
	t.Run("returns the work dir, its layers and their merge", func(t *testing.T) {
		// Arrange
		dirs := nestedDirs(t, 1)
		writeRCIn(t, dirs[0], `namespace = "outer"`)
		childRC := writeRCIn(t, dirs[1], `namespace = "inner"`)

		// Act
		project, err := Load(dirs[1])

		// Assert
		require.NoError(t, err)
		assert.Equal(t, dirs[1], project.WorkDir)
		require.Len(t, project.Layers, 2)
		assert.Equal(t, childRC, project.Layers[1].Path)
		assert.Equal(t, "inner", project.Config.Namespace)
	})

	t.Run("merge error returns only the work dir", func(t *testing.T) {
		// Arrange
		dirs := nestedDirs(t, 1)
		writeToolFile(t, dirs[0], "testtool")
		writeToolFile(t, dirs[1], "testtool")

		// Act
		project, err := Load(dirs[1])

		// Assert
		require.Error(t, err)
		assert.Equal(t, Project{WorkDir: dirs[1]}, project)
	})

	t.Run("invalid file returns only the work dir", func(t *testing.T) {
		// Arrange
		dir := t.TempDir()
		writeRCIn(t, dir, "not valid toml [[[")

		// Act
		project, err := Load(dir)

		// Assert
		require.Error(t, err)
		assert.Equal(t, Project{WorkDir: dir}, project)
	})
}

func TestInnermostLayer(t *testing.T) {
	outer := Layer{Path: "/example.test/.agenticrc.toml", Config: &Config{DockerContext: "outer"}}
	inner := Layer{Path: "/example.test/project/.agenticrc.toml", Config: &Config{DockerContext: "inner"}}
	unset := Layer{Path: "/example.test/project/sub/.agenticrc.toml", Config: &Config{}}
	hasContext := func(rc *Config) bool { return rc.DockerContext != "" }

	for _, tc := range []struct {
		name     string
		layers   []Layer
		wantPath string
		wantOK   bool
	}{
		{name: "innermost setting layer wins", layers: []Layer{outer, inner, unset}, wantPath: inner.Path, wantOK: true},
		{name: "none set", layers: []Layer{unset}},
		{name: "no layers"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			path, ok := InnermostLayer(tc.layers, hasContext)

			// Assert
			assert.Equal(t, tc.wantPath, path)
			assert.Equal(t, tc.wantOK, ok)
		})
	}
}

func TestConfig_Tool(t *testing.T) {
	rc := &Config{Tools: []Tool{validTool()}}

	for _, tc := range []struct {
		name   string
		tool   string
		wantOK bool
	}{
		{name: "finds a defined tool", tool: "testtool", wantOK: true},
		{name: "misses an undefined tool", tool: "claude"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			tool, ok := rc.Tool(tc.tool)

			// Assert
			assert.Equal(t, tc.wantOK, ok)
			if tc.wantOK {
				assert.Equal(t, validTool(), tool)
			}
		})
	}
}
