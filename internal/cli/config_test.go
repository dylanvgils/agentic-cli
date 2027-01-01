package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc/agenticrctest"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// registryLoginRC is a config with a Docker registry login.
const registryLoginRC = `
[[run.proxy.credentials]]
preset = "docker-registry"
host = "registry.example.test"
username = "test"
secret = "store:registry"
`

func Test_printGlobalConfig(t *testing.T) {
	home := filepath.Join("/home", "user", ".agentic")
	configFile := filepath.Join(home, "agentic.json")
	stateFile := filepath.Join(home, "state.json")

	for _, tc := range []struct {
		name  string
		cfg   *agentichome.Config
		state *agentichome.State
		want  string
	}{
		{
			name:  "empty config",
			cfg:   &agentichome.Config{},
			state: &agentichome.State{},
			want: "Global (" + configFile + ")\n" +
				"  registry: (not set)\n" +
				"  docker_context: (not set)\n" +
				"  log_retention_days: 3  (default)\n" +
				"  apt_refresh_days: 7  (default)\n" +
				"  allowed_tools: all tools\n" +
				"  blocked_workspaces: (none)\n" +
				"  marketplaces: (none)\n" +
				"  trusted_dirs: (none)  [" + stateFile + "]\n",
		},
		{
			name: "every setting set",
			cfg: &agentichome.Config{
				Registry:         "myregistry.example.com",
				DockerContext:    "prod",
				LogRetentionDays: 9,
				AptRefreshDays:   5,
				AllowedTools:     []string{"claude", "copilot"},
				BlockedWorkspaces: []string{
					"~/private",
					"/example/secrets",
				},
				Marketplaces: []agenticrc.Marketplace{
					{
						Name: "acme",
						URL:  "https://git.example.test/acme.git",
					},
				},
			},
			state: &agentichome.State{TrustedDirs: []string{"/home/user/projects", "/home/user/work"}},
			want: "Global (" + configFile + ")\n" +
				"  registry: myregistry.example.com\n" +
				"  docker_context: prod\n" +
				"  log_retention_days: 9\n" +
				"  apt_refresh_days: 5\n" +
				"  allowed_tools: claude, copilot\n" +
				"  blocked_workspaces:\n" +
				"    - ~/private\n" +
				"    - /example/secrets\n" +
				"  marketplaces:\n" +
				"    - acme (https://git.example.test/acme.git)\n" +
				"  trusted_dirs:  [" + stateFile + "]\n" +
				"    - /home/user/projects\n" +
				"    - /home/user/work\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			buf := iostreamstest.StubOut(t)

			// Act
			printGlobalConfig(home, tc.cfg, tc.state)

			// Assert
			assert.Equal(t, tc.want, buf.String())
		})
	}
}

func Test_printProjectConfig(t *testing.T) {
	dockerCaps := (&docker.Client{}).Capabilities()

	t.Run("no layers", func(t *testing.T) {
		// Arrange
		buf := iostreamstest.StubOut(t)

		// Act
		printProjectConfig(agenticrc.Project{}, dockerCaps)

		// Assert
		assert.Equal(t, "Project (.agenticrc.toml)\n  (no .agenticrc.toml files found)\n", buf.String())
	})

	t.Run("groups keys under table headers", func(t *testing.T) {
		// Arrange
		buf := iostreamstest.StubOut(t)
		project := agenticrc.Project{
			Layers: []agenticrc.Layer{{Path: "/project/.agenticrc.toml", Config: &agenticrc.Config{}}},
			Config: &agenticrc.Config{},
		}

		// Act
		printProjectConfig(project, dockerCaps)

		// Assert
		want := `Project (.agenticrc.toml, 1 file)
  namespace: agentic  (default)
  docker_context: (not set)
  marketplaces: (none)
  tools: (none)

  [build]
    bases: (none)
    versions: (none)
    apt_packages: (none)
    aqua_packages: (none)
    custom_installs: (none)

  [run]
    pids_limit: 1024  (default)
    cpus: 4  (default)
    memory: 4g  (default)
    mounts: (none)
    sandbox_dirs: (none)
    sandbox_dirs_storage: directory  (default)
    env: (none)
    ports: (none)
    args: (none)
    allowed_tools: all tools  (default)
    runtime: docker  (default)
    check_updates: true  (default)

  [run.instructions]
    enabled: true  (default)
    custom: (none)

  [run.proxy]
    enabled: false  (default)
    mode: enforce  (default)
    backend: agentic  (default)
    allowed_hosts: (none)
    allowed_paths: (none)
    credentials: (none)
    integrations: (none)

  [run.dind]
    enabled: false  (default)
    pids_limit: 1024  (default)
    cpus: 4  (default)
    memory: 4g  (default)
`
		assert.Equal(t, want, buf.String())
	})

	t.Run("multi layers name the file count", func(t *testing.T) {
		// Arrange
		buf := iostreamstest.StubOut(t)
		project := agenticrc.Project{
			Layers: []agenticrc.Layer{
				{Path: "/home/.agenticrc.toml", Config: &agenticrc.Config{}},
				{Path: "/project/.agenticrc.toml", Config: &agenticrc.Config{}},
			},
			Config: &agenticrc.Config{},
		}

		// Act
		printProjectConfig(project, dockerCaps)

		// Assert
		assert.Contains(t, buf.String(), "Project (.agenticrc.toml, 2 files)")
	})
}

func Test_projectSections(t *testing.T) {
	dockerCaps := (&docker.Client{}).Capabilities()

	for _, tc := range []struct {
		name        string
		outer       string
		inner       string
		caps        sandbox.Capabilities
		wantEnabled string
		wantBackend string
	}{
		{
			name:        "docker defaults to agentic-proxy",
			caps:        dockerCaps,
			wantEnabled: "false",
			wantBackend: agenticrc.BackendAgentic,
		},
		{
			name:        "docker ignores a native backend",
			inner:       "[run.proxy]\nbackend = \"native\"\n",
			caps:        dockerCaps,
			wantEnabled: "false",
			wantBackend: agenticrc.BackendAgentic,
		},
		{
			name:        "msb native credentials leave the proxy off",
			outer:       "[run]\nruntime = \"microsandbox\"\n",
			inner:       "[[run.proxy.credentials]]\npreset = \"github\"\nsecret = \"~/.config/test-secret\"\n",
			caps:        (&microsandbox.Client{}).Capabilities(false),
			wantEnabled: "false",
			wantBackend: agenticrc.BackendNative,
		},
		{
			name:        "a registry login leaves the proxy off without dind",
			inner:       registryLoginRC,
			caps:        dockerCaps,
			wantEnabled: "false",
			wantBackend: agenticrc.BackendAgentic,
		},
		{
			name:        "a registry login turns the proxy on with dind",
			inner:       "[run.dind]\nenabled = true\n" + registryLoginRC,
			caps:        dockerCaps,
			wantEnabled: "true",
			wantBackend: agenticrc.BackendAgentic,
		},
		{
			name:        "limits merge over layers",
			outer:       "[run]\ncpus = \"8\"\n",
			inner:       "[run.dind]\nmemory = \"16g\"\n",
			caps:        dockerCaps,
			wantEnabled: "false",
			wantBackend: agenticrc.BackendAgentic,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			project := loadLayers(t, tc.outer, tc.inner)
			rc := project.Config
			limits := precedence.ResourceLimitsFor(sandbox.ResourceLimits{}, rc)
			dindLimits := precedence.DindResourceLimitsFor(sandbox.ResourceLimits{}, rc, limits)

			// Act
			sections := projectSections(project.Layers, rc, tc.caps)
			shown := shownByKey(sections)

			// Assert
			assert.Equal(t, []string{tc.wantEnabled}, shown["run.proxy.enabled"])
			assert.Equal(t, []string{tc.wantBackend}, shown["run.proxy.backend"])
			assert.Equal(t, []string{precedence.ProxyModeName(rc)}, shown["run.proxy.mode"])
			assert.Equal(t, []string{dindLimits.PidsLimit}, shown["run.dind.pids_limit"])
			assert.Equal(t, []string{dindLimits.CPUs}, shown["run.dind.cpus"])
			assert.Equal(t, []string{dindLimits.Memory}, shown["run.dind.memory"])
		})
	}
}

func Test_projectSections_everyKey(t *testing.T) {
	// Arrange
	notShown := []string{
		// Only stops the layer search
		"root",
	}
	cfg := agenticrctest.Filled[agenticrc.Config]("x")
	layers := []agenticrc.Layer{{Path: "/example.test/.agenticrc.toml", Config: &cfg}}
	want := slices.DeleteFunc(agenticrctest.Keys[agenticrc.Config](), func(key string) bool {
		return slices.Contains(notShown, key)
	})

	// Act
	sections := projectSections(layers, &cfg, (&docker.Client{}).Capabilities())

	// Assert
	var shown []string
	for _, s := range sections {
		for _, f := range s.fields {
			shown = append(shown, strings.TrimPrefix(s.header+"."+f.key, "."))
		}
	}
	assert.ElementsMatch(t, want, shown, "every .agenticrc.toml key needs a field in projectSections, or a reason in notShown")
}

func Test_scalarField(t *testing.T) {
	namespace := func(rc *agenticrc.Config) string { return rc.Namespace }

	for _, tc := range []struct {
		name  string
		outer string
		inner string
		value string
		want  field
	}{
		{
			name:  "innermost layer that sets it is the source",
			outer: "outer",
			inner: "inner",
			value: "inner",
			want:  field{key: "namespace", entries: []entry{{value: "inner", source: "/project/.agenticrc.toml"}}},
		},
		{
			name:  "outer layer is the source when the inner one doesn't set it",
			outer: "outer",
			value: "outer",
			want:  field{key: "namespace", entries: []entry{{value: "outer", source: "/home/.agenticrc.toml"}}},
		},
		{
			name:  "default when no layer sets it",
			value: "agentic",
			want:  field{key: "namespace", entries: []entry{{value: "agentic"}}},
		},
		{name: "no entry without value or default", want: field{key: "namespace"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			layers := []agenticrc.Layer{
				{Path: "/home/.agenticrc.toml", Config: &agenticrc.Config{Namespace: tc.outer}},
				{Path: "/project/.agenticrc.toml", Config: &agenticrc.Config{Namespace: tc.inner}},
			}

			// Act
			f := scalarField(layers, "namespace", namespace, tc.value)

			// Assert
			assert.Equal(t, tc.want, f)
		})
	}
}

func Test_boolField(t *testing.T) {
	enabled := func(rc *agenticrc.Config) *bool { return rc.Run.Proxy.Enabled }
	on, off := true, false

	for _, tc := range []struct {
		name   string
		layers []agenticrc.Layer
		value  bool
		want   field
	}{
		{
			name: "innermost layer that sets it is the source",
			layers: []agenticrc.Layer{
				{
					Path:   "/home/.agenticrc.toml",
					Config: &agenticrc.Config{Run: agenticrc.Run{Proxy: agenticrc.Proxy{Enabled: &on}}},
				},
				{
					Path:   "/project/.agenticrc.toml",
					Config: &agenticrc.Config{Run: agenticrc.Run{Proxy: agenticrc.Proxy{Enabled: &off}}},
				},
			},
			want: field{key: "enabled", entries: []entry{{value: "false", source: "/project/.agenticrc.toml"}}},
		},
		{
			name:   "default when no layer sets it",
			layers: []agenticrc.Layer{{Path: "/project/.agenticrc.toml", Config: &agenticrc.Config{}}},
			value:  true,
			want:   field{key: "enabled", entries: []entry{{value: "true"}}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			f := boolField(tc.layers, "enabled", enabled, tc.value)

			// Assert
			assert.Equal(t, tc.want, f)
		})
	}
}

func Test_listField(t *testing.T) {
	// Arrange
	layers := []agenticrc.Layer{
		{Path: "/home/.agenticrc.toml", Config: &agenticrc.Config{Run: agenticrc.Run{Mounts: []string{"a:/a"}}}},
		{Path: "/project/.agenticrc.toml", Config: &agenticrc.Config{Run: agenticrc.Run{Mounts: []string{"b:/b"}}}},
	}
	mounts := func(rc *agenticrc.Config) []string { return rc.Run.Mounts }

	// Act
	f := listField(layers, "mounts", mounts)

	// Assert
	assert.Equal(t, field{key: "mounts", list: true, entries: []entry{
		{value: "a:/a", source: "/home/.agenticrc.toml"},
		{value: "b:/b", source: "/project/.agenticrc.toml"},
	}}, f)
}

func Test_versionsField(t *testing.T) {
	// Arrange
	outer := "[build.versions]\njava = \"11\"\ngo = \"1.25\"\n"
	inner := "[build.versions]\njava = \"17\"\ngo = \"\"\n"
	project := loadLayers(t, outer, inner)

	// Act
	result := versionsField(project.Layers, project.Config.Build.Versions)

	// Assert
	want := field{
		key:  "versions",
		list: true,
		entries: []entry{
			{
				value:  "go@1.25",
				source: project.Layers[0].Path,
			},
			{
				value:  "java@17",
				source: project.Layers[1].Path,
			},
		},
	}
	assert.Equal(t, want, result)
}

func Test_allowedTools(t *testing.T) {
	for _, tc := range []struct {
		name  string
		tools []string
		want  string
	}{
		{
			name: "unset allows all tools",
			want: "all tools",
		},
		{
			name: "joins the tools",
			tools: []string{
				"claude",
				"codex",
			},
			want: "claude, codex",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got := allowedTools(tc.tools)

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}

func Test_writeSection(t *testing.T) {
	fields := []field{{key: "enabled", entries: []entry{{value: "true"}}}}

	for _, tc := range []struct {
		name    string
		section section
		want    string
	}{
		{
			name:    "top level has no header",
			section: section{fields: fields},
			want:    "  enabled: true  (default)\n",
		},
		{
			name:    "table indents its fields under the header",
			section: section{header: "run.proxy", fields: fields},
			want:    "\n  [run.proxy]\n    enabled: true  (default)\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			var b strings.Builder

			// Act
			writeSection(&b, tc.section)

			// Assert
			assert.Equal(t, tc.want, b.String())
		})
	}
}

func Test_writeField(t *testing.T) {
	for _, tc := range []struct {
		name string
		f    field
		want string
	}{
		{
			name: "scalar from a layer",
			f:    field{key: "cpus", entries: []entry{{value: "8", source: "/p/.agenticrc.toml"}}},
			want: "  cpus: 8  [/p/.agenticrc.toml]\n",
		},
		{
			name: "scalar default",
			f:    field{key: "cpus", entries: []entry{{value: "4"}}},
			want: "  cpus: 4  (default)\n",
		},
		{
			name: "scalar not set",
			f:    field{key: "docker_context"},
			want: "  docker_context: (not set)\n",
		},
		{
			name: "empty list",
			f:    field{key: "mounts", list: true},
			want: "  mounts: (none)\n",
		},
		{
			name: "list entries",
			f:    field{key: "mounts", list: true, entries: []entry{{value: "a", source: "/p/.agenticrc.toml"}}},
			want: "  mounts:\n    - a  [/p/.agenticrc.toml]\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			var b strings.Builder

			// Act
			writeField(&b, tc.f, "  ")

			// Assert
			assert.Equal(t, tc.want, b.String())
		})
	}
}

func Test_customInstallNames(t *testing.T) {
	// Arrange
	rc := &agenticrc.Config{}
	rc.Build.CustomInstalls = []agenticrc.CustomInstall{{Name: "golangci-lint"}, {Name: "terraform"}}

	// Act
	result := customInstallNames(rc)

	// Assert
	assert.Equal(t, []string{"golangci-lint", "terraform"}, result)
}

func Test_definedToolNames(t *testing.T) {
	// Arrange
	rc := &agenticrc.Config{Tools: []agenticrc.Tool{{Name: "aider"}, {Name: "goose"}}}

	// Act
	result := definedToolNames(rc)

	// Assert
	assert.Equal(t, []string{"aider", "goose"}, result)
}

func Test_envKeys(t *testing.T) {
	// Arrange
	rc := &agenticrc.Config{Run: agenticrc.Run{Env: []string{"TOKEN=test-secret", "HOME_DIR"}}}

	// Act
	result := envKeys(rc)

	// Assert
	assert.Equal(t, []string{"TOKEN", "HOME_DIR"}, result)
}

func Test_toolArgs(t *testing.T) {
	// Arrange
	rc := &agenticrc.Config{Run: agenticrc.Run{Args: map[string][]string{
		"copilot": {"--disable-client-telemetry", "--example"},
		"claude":  {"--verbose"},
	}}}

	// Act
	result := toolArgs(rc)

	// Assert
	assert.Equal(t, []string{"claude: --verbose", "copilot: --disable-client-telemetry --example"}, result)
}

func Test_allowedPaths(t *testing.T) {
	// Arrange
	rc := &agenticrc.Config{Run: agenticrc.Run{Proxy: agenticrc.Proxy{AllowedPaths: []agenticrc.AllowedPath{
		{Host: "raw.example.test", Paths: []string{"/org/repo/**", "/org/*/README.md"}},
	}}}}

	// Act
	result := allowedPaths(rc)

	// Assert
	assert.Equal(t, []string{"raw.example.test /org/repo/**, /org/*/README.md"}, result)
}

func Test_credentialNames(t *testing.T) {
	// Arrange
	rc := &agenticrc.Config{Run: agenticrc.Run{Proxy: agenticrc.Proxy{Credentials: []agenticrc.Credential{
		{Preset: "anthropic", Secret: "~/.secrets/a"},
		{Hosts: []string{"api.example.test", "upload.example.test"}, Header: "Authorization", Secret: "~/.secrets/b"},
		{Preset: "github", Host: "acme.ghe.com", Secret: "~/.secrets/c"},
		{Preset: "openrouter", Secret: "~/.secrets/d", Tools: []string{"opencode", "claude"}},
		{Preset: "docker-registry", Host: "registry.example.test", Push: true, Secret: "~/.secrets/e"},
	}}}}

	// Act
	result := credentialNames(rc)

	// Assert
	want := []string{
		"anthropic",
		"api.example.test, upload.example.test",
		"github (acme.ghe.com)",
		"openrouter tools: opencode, claude",
		"docker-registry (registry.example.test, push)",
	}
	assert.Equal(t, want, result)
}

func Test_marketplaceNames(t *testing.T) {
	// Arrange
	marketplaces := []agenticrc.Marketplace{
		{Name: "acme", URL: "https://git.example.test/acme.git"},
		{Name: "team", URL: "https://git.example.test/team.git", Tools: []string{"claude", "copilot"}},
		{
			Name:    "skills",
			URL:     "https://git.example.test/skills.git",
			Tools:   []string{"claude"},
			Plugins: []string{"dev", "lint"},
		},
	}

	// Act
	result := marketplaceNames(marketplaces)

	// Assert
	assert.Equal(t, []string{
		"acme (https://git.example.test/acme.git)",
		"team (https://git.example.test/team.git) tools: claude, copilot",
		"skills (https://git.example.test/skills.git) tools: claude plugins: dev, lint",
	}, result)
}

func Test_withTools(t *testing.T) {
	for _, tc := range []struct {
		name  string
		tools agenticrc.ToolList
		want  string
	}{
		{
			name: "no tools keeps the name",
			want: "acme",
		},
		{
			name: "appends the tools",
			tools: agenticrc.ToolList{
				"claude",
				"copilot",
			},
			want: "acme tools: claude, copilot",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := withTools("acme", tc.tools)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func Test_customInstructions(t *testing.T) {
	for _, tc := range []struct {
		name   string
		custom string
		want   []string
	}{
		{
			name: "unset",
		},
		{
			name:   "one line",
			custom: "Use make.\n",
			want:   []string{"(1 line)"},
		},
		{
			name:   "several lines",
			custom: "Use make.\nRun lint.\n",
			want:   []string{"(2 lines)"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			rc := &agenticrc.Config{Run: agenticrc.Run{Instructions: agenticrc.Instructions{Custom: tc.custom}}}

			// Act
			result := customInstructions(rc)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func Test_showConfig(t *testing.T) {
	// Arrange
	withTempToolHome(t)
	dir := t.TempDir()
	writeRC(t, dir, "root = true\nnamespace = \"work\"\n")
	t.Chdir(dir)

	// Act
	var err error
	out := iostreamstest.CaptureOut(t, func() { err = showConfig(configCmd, nil) })

	// Assert - the global section, then the project layers from the working dir
	require.NoError(t, err)
	assert.Contains(t, out, "Global (")
	assert.Contains(t, out, "Project (.agenticrc.toml, 1 file)")
	assert.Contains(t, out, "work")
	assert.Less(t, strings.Index(out, "Global ("), strings.Index(out, "Project ("))
}

func Test_showConfig_format(t *testing.T) {
	withTempToolHome(t)
	dirs := []string{t.TempDir()}
	dirs = append(dirs, filepath.Join(dirs[0], "sub"))
	require.NoError(t, os.Mkdir(dirs[1], 0o755))
	writeRC(t, dirs[0], "root = true\nnamespace = \"outer\"\n[build]\napt_packages = [\"make\"]\n")
	writeRC(t, dirs[1], "namespace = \"inner\"\n[build]\napt_packages = [\"jq\"]\n")
	t.Chdir(dirs[1])

	t.Run("toml prints the merged layers as one standalone file", func(t *testing.T) {
		// Arrange
		stubFlag(t, configCmd, "format", "toml")

		// Act
		var err error
		out := iostreamstest.CaptureOut(t, func() { err = showConfig(configCmd, nil) })

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "root = true\nnamespace = \"inner\"\n\n[build]\napt_packages = [\"make\", \"jq\"]\n", out)
	})

	t.Run("unknown format returns error", func(t *testing.T) {
		// Arrange
		stubFlag(t, configCmd, "format", "yaml")

		// Act
		err := showConfig(configCmd, nil)

		// Assert
		require.ErrorContains(t, err, `unknown --format "yaml"`)
	})
}

func Test_showConfig_brokenHome(t *testing.T) {
	// Arrange
	home := t.TempDir()
	stubToolHome(t, home)
	t.Chdir(t.TempDir())
	configFile := agentichome.ConfigFile(home)
	require.NoError(t, os.WriteFile(configFile, []byte(`{"example":true}`), 0o600))
	stubFlag(t, configCmd, "format", "toml")

	// Act
	err := showConfig(configCmd, nil)

	// Assert - toml doesn't show agentic.json, but still refuses a broken one
	assert.EqualError(t, err, "parse "+configFile+`: json: unknown field "example"`)
}

func TestConfigDocs_everyKey(t *testing.T) {
	// Arrange
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "config.md"))
	require.NoError(t, err)
	all := append(agenticrctest.AllKeys[agenticrc.Config](), agenticrctest.Tables[agenticrc.Config]()...)
	// Tool file keys are documented in docs/tools.md
	isToolKey := func(key string) bool { return key == "tools" || strings.HasPrefix(key, "tools.") }
	want := slices.DeleteFunc(all, isToolKey)

	// Act
	keys := documentedKeys(string(data))

	// Assert
	assert.ElementsMatch(t, want, keys, "every .agenticrc.toml key and table needs a row or heading in docs/config.md")
}

// documentedKeys returns what the .agenticrc.toml section of docs/config.md documents: the table of each "### `[x]`"
// heading, and x.<key> for each row of a table whose first column is Key ("### Top-level keys" rows have no table).
func documentedKeys(doc string) []string {
	_, section, _ := strings.Cut(doc, "\n## `.agenticrc.toml`\n")
	section, _, _ = strings.Cut(section, "\n## ")

	var keys []string
	table := ""
	inKeyTable := false
	for line := range strings.SplitSeq(section, "\n") {
		switch {
		case strings.HasPrefix(line, "### `"):
			table = strings.Trim(strings.TrimPrefix(line, "### "), "`[]")
			keys = append(keys, table)
			inKeyTable = false
		case strings.HasPrefix(line, "### "):
			table = ""
			inKeyTable = false
		case strings.HasPrefix(line, "| Key "):
			inKeyTable = true
		case inKeyTable && strings.HasPrefix(line, "| `"):
			key := strings.Trim(strings.TrimSpace(strings.Split(line, "|")[1]), "`")
			keys = append(keys, strings.TrimPrefix(table+"."+key, "."))
		case !strings.HasPrefix(line, "|"):
			inKeyTable = false
		}
	}

	// A list of tables is both a row of its parent and its own heading
	slices.Sort(keys)
	return slices.Compact(keys)
}
