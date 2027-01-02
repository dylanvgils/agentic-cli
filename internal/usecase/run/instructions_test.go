package run

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox/microsandboxtest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_Service_buildInstructions(t *testing.T) {
	target := Target{ToolName: "claude", ImageName: "agentic-claude"}

	t.Run("disabled via config returns empty string", func(t *testing.T) {
		// Arrange
		disabled := false
		c := newTestRunConfig(t)
		c.RC = &agenticrc.Config{Run: agenticrc.Run{Instructions: agenticrc.Instructions{Enabled: &disabled}}}

		// Act
		content := newTestService(&dockertest.Fake{}, nil).buildInstructions(c)

		// Assert
		assert.Empty(t, content)
	})

	t.Run("tool without an instructions file returns empty string", func(t *testing.T) {
		// Arrange
		c := newTestRunConfig(t)
		c.Tool.Runtime.InstructionsFile = ""
		svc := newTestService(&dockertest.Fake{}, nil)

		// Act
		content := svc.buildInstructions(c)

		// Assert
		assert.Empty(t, content)
	})

	built := &dockertest.Fake{
		InspectImageFn: func(string) (*docker.ImageInfo, error) {
			return &docker.ImageInfo{
				Base:           "node@24.2.0,java@21.0.1",
				Apt:            "make,gcc",
				Aqua:           "example/tool@v1.0.0",
				CustomInstalls: "helm",
				ContainerHome:  "/home/agent",
			}, nil
		},
	}
	custom := agenticrc.Instructions{Custom: "Always run go test before finishing."}
	proxyRC := agenticrc.Proxy{
		AllowedHosts: []string{"extra.example.test"},
		AllowedPaths: []agenticrc.AllowedPath{
			{Host: "raw.example.test", Paths: []string{"/org/repo/**"}},
		},
	}

	registryRC := agenticrc.Proxy{Credentials: []agenticrc.Credential{
		{
			Preset:   agenticrc.PresetDockerRegistry,
			Host:     "registry.example.test",
			Username: "robot$test",
			Secret:   "store:registry",
		},
	}}

	pushRC := agenticrc.Proxy{Credentials: slices.Clone(registryRC.Credentials)}
	pushRC.Credentials[0].Push = true // msb's own rules refuse a pull-only login

	cases := []struct {
		golden string
		docker *dockertest.Fake
		msb    *microsandboxtest.Fake
		tool   string
		flags  Flags
		rc     agenticrc.Run
		// pin sets what resolveRun wouldn't, to reach a renderer branch
		pin func(c *runConfig)
	}{
		{
			golden: "no-image",
			docker: &dockertest.Fake{},
			tool:   "claude",
			flags:  Flags{Proxy: precedence.ProxyInput{NoProxy: true}},
		},
		{
			golden: "container",
			docker: built,
			tool:   "claude",
			flags:  Flags{Volumes: []string{"./data:/data:ro"}},
			rc:     agenticrc.Run{Mounts: []string{"go-mod:$CONTAINER_HOME/go"}, Instructions: custom},
		},
		{
			golden: "container-sandbox-dirs",
			docker: built,
			tool:   "claude",
			flags:  Flags{Proxy: precedence.ProxyInput{NoProxy: true}},
			pin: func(c *runConfig) {
				c.Mounts.SandboxDirs = parseMounts(t, "", "app-modules:/workspace/node_modules", "app-venv:/workspace/.venv")
			},
		},
		{
			golden: "container-proxy-dind",
			docker: built,
			tool:   "claude",
			flags: Flags{
				Proxy:      precedence.ProxyInput{ProxyFlag: true},
				Dind:       precedence.DindInput{DindFlag: true},
				DindLimits: sandbox.ResourceLimits{CPUs: "2"},
			},
			rc: agenticrc.Run{
				Proxy: proxyRC,
				Dind:  agenticrc.Dind{Limits: agenticrc.Limits{Memory: "6g"}},
			},
		},
		{
			golden: "container-registry-dind",
			docker: built,
			tool:   "claude",
			flags:  Flags{Dind: precedence.DindInput{DindFlag: true}},
			rc:     agenticrc.Run{Proxy: registryRC},
		},
		{
			golden: "container-monitor-registry-dind",
			docker: built,
			tool:   "claude",
			flags: Flags{
				Proxy: precedence.ProxyInput{MonitorFlag: true},
				Dind:  precedence.DindInput{DindFlag: true},
			},
			rc: agenticrc.Run{Proxy: registryRC},
		},
		{
			golden: "container-ports-dind",
			docker: built,
			tool:   "claude",
			flags: Flags{
				Proxy: precedence.ProxyInput{NoProxy: true},
				Dind:  precedence.DindInput{DindFlag: true},
				Ports: []string{
					"3000",
					"8080:5173",
				},
			},
		},
		{
			golden: "container-monitor",
			docker: built,
			tool:   "copilot",
			flags:  Flags{Proxy: precedence.ProxyInput{MonitorFlag: true}},
			rc:     agenticrc.Run{Proxy: proxyRC},
		},
		{
			golden: "vm",
			docker: built,
			msb:    &microsandboxtest.Fake{},
			tool:   "copilot",
			flags: Flags{
				Runtime: sandbox.RuntimeMicrosandbox,
				Limits: sandbox.ResourceLimits{
					CPUs:   "3",
					Memory: "6g",
				},
			},
			rc: agenticrc.Run{Instructions: custom},
		},
		{
			golden: "vm-proxy-dind",
			docker: built,
			msb:    &microsandboxtest.Fake{},
			tool:   "opencode",
			flags: Flags{
				Runtime: sandbox.RuntimeMicrosandbox,
				Proxy: precedence.ProxyInput{
					ProxyFlag: true,
					Backend:   agenticrc.BackendNative,
				},
				Dind: precedence.DindInput{DindFlag: true},
			},
			rc: agenticrc.Run{Proxy: agenticrc.Proxy{
				AllowedHosts: []string{"extra.example.test", "raw.example.test"},
			}},
		},
		{
			golden: "vm-registry-dind",
			docker: built,
			msb:    &microsandboxtest.Fake{},
			tool:   "claude",
			flags: Flags{
				Runtime: sandbox.RuntimeMicrosandbox,
				Proxy: precedence.ProxyInput{
					NoProxy: true,
					Backend: agenticrc.BackendNative,
				},
				Dind: precedence.DindInput{DindFlag: true},
			},
			rc: agenticrc.Run{Proxy: pushRC},
		},
		{
			golden: "vm-ports-dind",
			docker: built,
			msb:    &microsandboxtest.Fake{},
			tool:   "claude",
			flags: Flags{
				Runtime: sandbox.RuntimeMicrosandbox,
				Proxy:   precedence.ProxyInput{NoProxy: true},
				Dind:    precedence.DindInput{DindFlag: true},
				Ports:   []string{"3000"},
			},
		},
		{
			golden: "vm-agentic-proxy-dind",
			docker: built,
			msb:    &microsandboxtest.Fake{},
			tool:   "claude",
			flags: Flags{
				Runtime: sandbox.RuntimeMicrosandbox,
				Dind:    precedence.DindInput{DindFlag: true},
			},
		},
	}
	for _, tc := range cases {
		t.Run("renders "+tc.golden, func(t *testing.T) {
			// Arrange
			var m Microsandbox
			if tc.msb != nil {
				m = tc.msb
			}
			svc := newTestService(tc.docker, m)
			req := Request{
				Target: target,
				Tool:   toolConfig(tc.tool),
				Flags:  tc.flags,
			}
			c, err := resolveWith(t, svc, req, &agenticrc.Config{Run: tc.rc})
			require.NoError(t, err)
			if tc.pin != nil {
				tc.pin(&c)
			}

			// Act
			content := svc.buildInstructions(c)

			// Assert
			assertGolden(t, filepath.Join("instructions", tc.golden+".md"), content)
		})
	}
}

func Test_Service_prepareInstructions(t *testing.T) {
	t.Run("disabled strips the persistent file's managed block without mounting anything", func(t *testing.T) {
		// Arrange
		c := newTestRunConfig(t)
		require.NoError(t, setupToolState(c.Tool, c.Homes.Tool))
		require.NoError(t, writeToolInstructions(c.Tool.Runtime, c.Homes.Tool, "stale block"))
		hostPath := c.Tool.Runtime.InstructionsHostPath(c.Homes.Tool)

		// Act
		mountSpec, err := newTestService(&dockertest.Fake{}, nil).prepareInstructions(c, testRunID, "")

		// Assert
		require.NoError(t, err)
		assert.Empty(t, mountSpec)
		got, err := os.ReadFile(hostPath)
		require.NoError(t, err)
		assert.Empty(t, string(got))
	})

	for _, tc := range []struct {
		name    string
		content string
		mounted bool
	}{
		{
			name:    "dry run mounts the snapshot without writing",
			content: "generated block",
			mounted: true,
		},
		{name: "disabled dry run keeps the persistent file"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			stubRunTempDir(t)
			c := newTestRunConfig(t)
			c.DryRun = true
			require.NoError(t, writeToolInstructions(c.Tool.Runtime, c.Homes.Tool, "stale block"))
			hostPath := c.Tool.Runtime.InstructionsHostPath(c.Homes.Tool)
			before, err := os.ReadFile(hostPath)
			require.NoError(t, err)
			svc := newTestService(&dockertest.Fake{}, nil)

			// Act
			mountSpec, err := svc.prepareInstructions(c, testRunID, tc.content)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.mounted, mountSpec != "")
			assert.NoFileExists(t, snapshotPath(testRunID, hostPath))
			after, err := os.ReadFile(hostPath)
			require.NoError(t, err)
			assert.Equal(t, string(before), string(after))
		})
	}

	t.Run("tool without an instructions file mounts nothing", func(t *testing.T) {
		// Arrange
		stubRunTempDir(t)
		c := newTestRunConfig(t)
		c.Tool.Runtime.InstructionsFile = ""
		svc := newTestService(&dockertest.Fake{}, nil)

		// Act
		mountSpec, err := svc.prepareInstructions(c, testRunID, "generated block")

		// Assert
		require.NoError(t, err)
		assert.Empty(t, mountSpec)
		snapshot := filepath.Join(sandbox.RunTempDir(testRunID), "instructions.md")
		assert.NoFileExists(t, snapshot)
	})

	t.Run("enabled mounts the run's snapshot over the tool's instructions path", func(t *testing.T) {
		// Arrange
		stubRunTempDir(t)
		c := newTestRunConfig(t)
		require.NoError(t, setupToolState(c.Tool, c.Homes.Tool))

		// Act
		mountSpec, err := newTestService(&dockertest.Fake{}, nil).prepareInstructions(c, testRunID, "generated block")

		// Assert
		require.NoError(t, err)
		snapshot := filepath.Join(sandbox.RunTempDir(testRunID), "instructions.md")
		assert.Equal(t, sandbox.VolumeMount(snapshot, "$CONTAINER_HOME/.claude/CLAUDE.md"), mountSpec)
		got, err := os.ReadFile(snapshot)
		require.NoError(t, err)
		assert.Contains(t, string(got), "generated block")
	})
}

// The exact merge/strip format is FinalizeSnapshot's own, covered in the instructions package; this only checks that
// saveSnapshot finds the run's snapshot and its tool's file.
func Test_saveSnapshot(t *testing.T) {
	t.Run("saves the run's snapshot to its tool's file and removes it", func(t *testing.T) {
		// Arrange
		stubRunTempDir(t)
		claude := toolConfig("claude")
		run := sandbox.RunRef{
			ID:               testRunID,
			ToolHome:         t.TempDir(),
			InstructionsFile: claude.Runtime.InstructionsFile,
		}
		require.NoError(t, setupToolState(claude, run.ToolHome))
		c := newTestRunConfig(t)
		c.Homes.Tool = run.ToolHome
		mountSpec, err := newTestService(&dockertest.Fake{}, nil).prepareInstructions(c, run.ID, "generated block")
		require.NoError(t, err)
		snapshot := parseMounts(t, "", mountSpec)[0].Source
		require.NoError(t, appendFile(snapshot, "\nuser note\n"))

		svc := newTestService(&dockertest.Fake{}, nil)

		// Act
		err = svc.saveSnapshot(run)

		// Assert
		require.NoError(t, err)
		assert.NoFileExists(t, snapshot)
		got, err := os.ReadFile(claude.Runtime.InstructionsHostPath(run.ToolHome))
		require.NoError(t, err)
		assert.Equal(t, "user note\n", string(got))
	})

	for _, tc := range []struct {
		name string
		file string
	}{
		{name: "without a snapshot there is nothing to save", file: "claude/data/CLAUDE.md"},
		{name: "without an instructions file there is nothing to save"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			stubRunTempDir(t)
			run := sandbox.RunRef{ID: testRunID, ToolHome: t.TempDir(), InstructionsFile: tc.file}
			svc := newTestService(&dockertest.Fake{}, nil)

			// Act
			err := svc.saveSnapshot(run)

			// Assert
			require.NoError(t, err)
		})
	}
}

func TestPreviewInstructions(t *testing.T) {
	t.Run("merges the persisted host file's content into the preview", func(t *testing.T) {
		// Arrange
		req := newResolveRequest(t)
		require.NoError(t, setupToolState(req.Tool, req.Flags.ToolHome))
		hostPath := req.Tool.Runtime.InstructionsHostPath(req.Flags.ToolHome)
		require.NoError(t, os.WriteFile(hostPath, []byte("my own global notes\n"), 0o640))

		// Act
		content, err := newTestService(&dockertest.Fake{}, nil).PreviewInstructions(req)

		// Assert
		require.NoError(t, err)
		assert.Contains(t, content, "## Precedence")
		assert.Contains(t, content, "my own global notes")
	})

	t.Run("previews a project tool without a stored definition", func(t *testing.T) {
		// Arrange
		defined := projectTool()
		defined.Run.Instructions = "$CONTAINER_HOME/.testtool/AGENTS.md"
		defined.Run.State = []agenticrc.ToolState{{Name: "data", Path: "$CONTAINER_HOME/.testtool"}}
		req := newResolveRequest(t)
		req.Target = Target{ToolName: "testtool"}
		req.Project.Config.Tools = []agenticrc.Tool{defined}
		var inspected string
		svc := newTestService(&dockertest.Fake{InspectImageFn: func(name string) (*docker.ImageInfo, error) {
			inspected = name
			return nil, nil
		}}, nil)

		// Act
		content, err := svc.PreviewInstructions(req)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "agentic-testtool", inspected)
		assert.Contains(t, content, "## Filesystem")
	})

	t.Run("leaves out another tool's registry login", func(t *testing.T) {
		// Arrange
		req := newRegistryRequest(t)
		req.Flags.Dind = precedence.DindInput{DindFlag: true}
		req.Project.Config.Run.Proxy.Credentials[0].Tools = agenticrc.ToolList{"copilot"}

		// Act
		content, err := newTestService(&dockertest.Fake{}, nil).PreviewInstructions(req)

		// Assert
		require.NoError(t, err)
		assert.Contains(t, content, "## Docker")
		assert.NotContains(t, content, "registry.example.test")
	})

	t.Run("ignores an invalid machine-wide marketplace", func(t *testing.T) {
		// Arrange
		req := newResolveRequest(t)
		configFile := agentichome.ConfigFile(req.Flags.ToolHome)
		require.NoError(t, os.WriteFile(configFile, []byte(`{"marketplaces": [{"name": "acme"}]}`), 0o600))

		// Act
		_, err := newTestService(&dockertest.Fake{}, nil).PreviewInstructions(req)

		// Assert
		require.NoError(t, err)
	})

	t.Run("disabled via config returns empty string", func(t *testing.T) {
		// Arrange
		req := newResolveRequest(t)
		disabled := false
		req.Project.Config.Run.Instructions.Enabled = &disabled

		// Act
		content, err := newTestService(&dockertest.Fake{}, nil).PreviewInstructions(req)

		// Assert
		require.NoError(t, err)
		assert.Empty(t, content)
	})
}

func Test_writeToolInstructions(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	rt := tools.Runtime{InstructionsFile: "example/data/NOTES.md"}

	// Act
	err := writeToolInstructions(rt, dir, "# Environment\n")

	// Assert
	require.NoError(t, err)
	got, err := os.ReadFile(filepath.Join(dir, tools.ToolsDirName, "example", "data", "NOTES.md"))
	require.NoError(t, err)
	assert.Contains(t, string(got), "\n# Environment\n")
}
