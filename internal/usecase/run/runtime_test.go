package run

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/marketplace"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox/microsandboxtest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestService_Apply(t *testing.T) {
	t.Run("runs the watched run's spec on its runner, then ends the run", func(t *testing.T) {
		// Arrange
		var ranSpec sandbox.RunSpec
		var dirDuringRun bool
		d := &dockertest.Fake{StartSidecarsFn: func(rs sandbox.RunSpec, _ string) (docker.Sidecars, error) {
			ranSpec = rs
			_, err := os.Stat(sandbox.RunTempDir(rs.RunID))
			dirDuringRun = err == nil
			return docker.Sidecars{}, nil
		}}
		w := &fakeWatchdog{}
		svc := newTestService(d, nil)
		svc.watchdog = w
		plan := newPlan(t, svc, newTestRunConfig(t))

		// Act
		err := svc.Apply(plan)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "agentic-claude", ranSpec.Image)
		require.Len(t, w.spawned, 1)
		assert.Equal(t, w.spawned[0].ID, ranSpec.RunID)
		assert.True(t, dirDuringRun)
		assert.NoDirExists(t, sandbox.RunTempDir(ranSpec.RunID))
	})

	t.Run("keeps the command log open in the run's log dir while the runner runs", func(t *testing.T) {
		// Arrange
		l := &fakeCommandLog{}
		closedDuringRun := -1
		d := &dockertest.Fake{StartSidecarsFn: func(sandbox.RunSpec, string) (docker.Sidecars, error) {
			closedDuringRun = l.closed
			return docker.Sidecars{}, nil
		}}
		svc := newTestService(d, nil)
		svc.commandLog = l
		plan := newPlan(t, svc, newTestRunConfig(t))

		// Act
		err := svc.Apply(plan)

		// Assert
		require.NoError(t, err)
		require.Len(t, l.opened, 1)
		assert.Equal(t, commandLogFileName, filepath.Base(l.opened[0]))
		assert.DirExists(t, filepath.Dir(l.opened[0]))
		assert.Equal(t, 0, closedDuringRun)
		assert.Equal(t, 1, l.closed)
	})

	t.Run("a failed build ends the run", func(t *testing.T) {
		// Arrange
		w := &fakeWatchdog{}
		svc := newTestService(&dockertest.Fake{}, nil)
		svc.watchdog = w
		c := newTestRunConfig(t)
		c.Env = []string{"TOOL_HOME=nope"}
		plan := newPlan(t, svc, c)

		// Act
		err := svc.Apply(plan)

		// Assert
		require.Error(t, err)
		require.Len(t, w.spawned, 1)
		assert.NoDirExists(t, sandbox.RunTempDir(w.spawned[0].ID))
	})

	t.Run("a spec relying on a feature the runtime lacks never reaches it and ends the run", func(t *testing.T) {
		// Arrange
		m := &microsandboxtest.Fake{}
		ran := stubRunImage(m)
		w := &fakeWatchdog{}
		d := &dockertest.Fake{InspectImageFn: inspectImageID()}
		svc := newTestService(d, m)
		svc.watchdog = w
		c := newTestRunConfig(t)
		c.Runtime.Name = sandbox.RuntimeMicrosandbox
		c.Egress.Mode = sandbox.EgressMonitor
		plan := newPlan(t, svc, c)

		// Act
		err := svc.Apply(plan)

		// Assert
		require.ErrorContains(t, err, "can't enforce proxy monitor mode")
		assert.Empty(t, *ran)
		require.Len(t, w.spawned, 1)
		assert.NoDirExists(t, sandbox.RunTempDir(w.spawned[0].ID))
	})
}

func TestService_sandboxDirMountpoints(t *testing.T) {
	for _, tc := range []struct {
		name    string
		run     func(*Service, *Plan) error
		created bool
	}{
		{name: "apply creates them", run: (*Service).Apply, created: true},
		{name: "dry run writes nothing", run: (*Service).DryRun},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			t.Chdir(t.TempDir())
			svc := newTestService(&dockertest.Fake{}, nil)
			c := newTestRunConfig(t)
			c.Mounts.SandboxDirs = parseMounts(t, "", "app-modules:/workspace/node_modules")
			plan := newPlan(t, svc, c)

			// Act
			err := tc.run(svc, plan)

			// Assert
			require.NoError(t, err)
			_, statErr := os.Stat("node_modules")
			assert.Equal(t, tc.created, statErr == nil)
		})
	}
}

func TestService_DryRun(t *testing.T) {
	t.Run("prints the unwatched run's spec through its runner without a log, then ends the run", func(t *testing.T) {
		// Arrange
		var printed sandbox.RunSpec
		d := &dockertest.Fake{DryRunFn: func(rs sandbox.RunSpec, _ string) error {
			printed = rs
			return nil
		}}
		w := &fakeWatchdog{}
		l := &fakeCommandLog{}
		svc := newTestService(d, nil)
		svc.watchdog = w
		svc.commandLog = l
		c := newTestRunConfig(t)
		plan := newPlan(t, svc, c)

		// Act
		err := svc.DryRun(plan)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "agentic-claude", printed.Image)
		assert.Empty(t, w.spawned)
		assert.NoDirExists(t, sandbox.RunTempDir(printed.RunID))
		assert.Empty(t, l.opened)
		assert.NoDirExists(t, filepath.Join(c.Homes.Tool, logging.DirName))
	})

	t.Run("a spec relying on a feature the runtime lacks is refused", func(t *testing.T) {
		// Arrange
		m := &microsandboxtest.Fake{DryRunFn: func(sandbox.RunSpec) error {
			t.Fatal("printed the spec")
			return nil
		}}
		svc := newTestService(&dockertest.Fake{}, m)
		c := newTestRunConfig(t)
		c.Runtime.Name = sandbox.RuntimeMicrosandbox
		c.Egress.Mode = sandbox.EgressMonitor
		plan := newPlan(t, svc, c)

		// Act
		err := svc.DryRun(plan)

		// Assert
		assert.ErrorContains(t, err, "can't enforce proxy monitor mode")
	})
}

func TestService_DryRun_toolHome(t *testing.T) {
	for _, tc := range []struct {
		name         string
		instructions bool
	}{
		{name: "instructions on", instructions: true},
		{name: "instructions off", instructions: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			iostreamstest.StubErr(t)
			t.Setenv("TMPDIR", t.TempDir())
			var printed sandbox.RunSpec
			d := &dockertest.Fake{
				InspectImageFn: dockertest.InspectReturns(&docker.ImageInfo{ContainerHome: "/home/agent"}, nil),
				DryRunFn: func(rs sandbox.RunSpec, _ string) error {
					printed = rs
					return nil
				},
			}
			svc := newSyncingService(d, func([]marketplace.Entry, func(marketplace.Entry) string) ([]marketplace.Result, error) {
				t.Error("synced the marketplaces")
				return nil, nil
			})
			req := newResolveRequest(t)
			req.Flags.DryRun = true
			rc := req.Project.Config
			rc.Run.Instructions.Enabled = &tc.instructions
			rc.Marketplaces = []agenticrc.Marketplace{{Name: "acme", URL: "https://git.example.test/acme.git"}}
			home := req.Flags.ToolHome
			require.NoError(t, writeToolInstructions(req.Tool.Runtime, home, "old block"))
			before := readTree(t, home)
			plan, err := svc.Resolve(req, &fakePrompter{})
			require.NoError(t, err)

			// Act
			err = svc.DryRun(plan)

			// Assert
			require.NoError(t, err)
			after := readTree(t, home)
			delete(after, filepath.Base(agentichome.StateFile(home)))
			assert.Equal(t, before, after)
			findMountTarget(t, printed.Mounts, "/home/agent/marketplaces/acme")
			assert.Equal(t, tc.instructions, hasTarget(printed.Mounts, "/home/agent/.claude/CLAUDE.md"))
		})
	}
}

func TestService_Capabilities(t *testing.T) {
	svc := newTestService(&dockertest.Fake{}, &microsandboxtest.Fake{})

	t.Run("uses the runtime and backend rc picks", func(t *testing.T) {
		// Arrange
		rc := &agenticrc.Config{Run: agenticrc.Run{
			Runtime: string(sandbox.RuntimeMicrosandbox),
			Proxy:   agenticrc.Proxy{Backend: agenticrc.BackendAgentic},
		}}

		// Act
		caps, err := svc.Capabilities(rc)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, (&microsandbox.Client{}).Capabilities(true), caps)
	})

	t.Run("an unknown runtime is an error", func(t *testing.T) {
		// Arrange
		rc := &agenticrc.Config{Run: agenticrc.Run{Runtime: "podman"}}

		// Act
		_, err := svc.Capabilities(rc)

		// Assert
		assert.EqualError(t, err, `unknown runtime "podman"`)
	})
}

func Test_Service_runner(t *testing.T) {
	svc := newTestService(&dockertest.Fake{}, &microsandboxtest.Fake{})

	t.Run("docker and the empty runtime get the docker runner", func(t *testing.T) {
		// Act
		docker, dockerErr := svc.runner(sandbox.RuntimeDocker, "")
		empty, emptyErr := svc.runner("", "")

		// Assert
		require.NoError(t, dockerErr)
		require.NoError(t, emptyErr)
		assert.Equal(t, dockerRunner{docker: svc.docker, sidecarImages: svc.sidecarImages}, docker)
		assert.Equal(t, dockerRunner{docker: svc.docker, sidecarImages: svc.sidecarImages}, empty)
	})

	t.Run("microsandbox gets the microsandbox runner", func(t *testing.T) {
		// Act
		r, err := svc.runner(sandbox.RuntimeMicrosandbox, "")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, microsandboxRunner{
			docker:        svc.docker,
			microsandbox:  svc.microsandbox,
			sidecarImages: svc.sidecarImages,
		}, r)
	})

	t.Run("microsandbox with the agentic backend gets the agentic-proxy runner", func(t *testing.T) {
		// Act
		r, err := svc.runner(sandbox.RuntimeMicrosandbox, agenticrc.BackendAgentic)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, microsandboxRunner{
			docker:        svc.docker,
			microsandbox:  svc.microsandbox,
			sidecarImages: svc.sidecarImages,
			agenticProxy:  true,
		}, r)
	})

	t.Run("every parseable runtime has a runner", func(t *testing.T) {
		for _, runtime := range sandbox.Runtimes {
			// Act
			_, err := svc.runner(runtime, "")

			// Assert
			assert.NoError(t, err, runtime)
		}
	})

	t.Run("an unknown runtime is an error", func(t *testing.T) {
		// Act
		_, err := svc.runner("podman", "")

		// Assert
		assert.ErrorContains(t, err, `unknown runtime "podman"`)
	})
}

func Test_Service_checkRuntime(t *testing.T) {
	t.Run("a missing capability stops before the msb checks", func(t *testing.T) {
		// Arrange
		req := newResolveRequest(t)
		req.Flags.Runtime = sandbox.RuntimeMicrosandbox
		req.Flags.Proxy.MonitorFlag = true
		checked := false
		m := &microsandboxtest.Fake{AvailableFn: func() error {
			checked = true
			return nil
		}}

		// Act
		_, err := newTestService(&dockertest.Fake{}, m).checkRuntime(req, chooseRuntime(req.Flags, req.Project.Config))

		// Assert
		require.ErrorContains(t, err, "does not support proxy monitor mode (--proxy-monitor)")
		assert.False(t, checked)
	})

	t.Run("an unknown runtime is an error", func(t *testing.T) {
		// Arrange
		req := newResolveRequest(t)
		req.Flags.Runtime = "podman"

		// Act
		_, err := newTestService(&dockertest.Fake{}, nil).checkRuntime(req, chooseRuntime(req.Flags, req.Project.Config))

		// Assert
		assert.ErrorContains(t, err, `unknown runtime "podman"`)
	})

	t.Run("integrations on native msb rules don't warn", func(t *testing.T) {
		// Arrange
		errLog := iostreamstest.StubErr(t)
		req := newResolveRequest(t)
		req.Flags.Runtime = sandbox.RuntimeMicrosandbox
		req.Flags.Proxy.ProxyFlag = true
		req.Flags.Proxy.Integrations = []string{"maven"}
		svc := newTestService(&dockertest.Fake{}, &microsandboxtest.Fake{})
		choice := chooseRuntime(req.Flags, req.Project.Config)

		// Act
		_, err := svc.checkRuntime(req, choice)

		// Assert
		require.NoError(t, err)
		assert.NotContains(t, errLog.String(), "integration")
	})

	t.Run("microsandbox runs its own checks", func(t *testing.T) {
		// Arrange
		req := newResolveRequest(t)
		req.Flags.Runtime = sandbox.RuntimeMicrosandbox
		m := &microsandboxtest.Fake{AvailableFn: func() error { return errors.New("msb not found on PATH") }}

		// Act
		_, err := newTestService(&dockertest.Fake{}, m).checkRuntime(req, chooseRuntime(req.Flags, req.Project.Config))

		// Assert
		assert.EqualError(t, err, "msb not found on PATH")
	})
}

func Test_Service_Teardown(t *testing.T) {
	for _, tc := range []struct {
		name        string
		runtime     sandbox.Runtime
		wantDocker  bool
		wantMsb     bool
		wantErrText string
	}{
		{
			name:       "docker tears down its containers",
			runtime:    sandbox.RuntimeDocker,
			wantDocker: true,
		},
		{
			name:       "microsandbox tears down its VM and its published proxy",
			runtime:    sandbox.RuntimeMicrosandbox,
			wantDocker: true,
			wantMsb:    true,
		},
		{
			name:        "an unknown runtime is an error",
			runtime:     "example",
			wantErrText: `unknown runtime "example"`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			stubRunTempDir(t)
			var dockerHome string
			var dockerID, msbID sandbox.RunID
			d := &dockertest.Fake{TeardownFn: func(toolHome string, got sandbox.RunID) error {
				dockerHome, dockerID = toolHome, got
				return nil
			}}
			m := &microsandboxtest.Fake{TeardownFn: func(got sandbox.RunID) error {
				msbID = got
				return nil
			}}
			run := sandbox.RunRef{
				ID:       testRunID,
				Runtime:  tc.runtime,
				ToolHome: "/example.test/home",
			}

			// Act
			err := newTestService(d, m).Teardown(run)

			// Assert
			if tc.wantErrText != "" {
				require.EqualError(t, err, tc.wantErrText)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantDocker, dockerID == testRunID)
			assert.Equal(t, tc.wantDocker, dockerHome == "/example.test/home")
			assert.Equal(t, tc.wantMsb, msbID == testRunID)
			assert.NoDirExists(t, sandbox.RunTempDir(testRunID))
		})
	}

	t.Run("microsandbox joins both errors", func(t *testing.T) {
		// Arrange
		d := &dockertest.Fake{TeardownFn: func(string, sandbox.RunID) error { return errors.New("stub: docker failed") }}
		m := &microsandboxtest.Fake{TeardownFn: func(sandbox.RunID) error { return errors.New("stub: msb failed") }}
		run := sandbox.RunRef{
			ID:       testRunID,
			Runtime:  sandbox.RuntimeMicrosandbox,
			ToolHome: "/example.test/home",
		}

		// Act
		err := newTestService(d, m).Teardown(run)

		// Assert
		require.ErrorContains(t, err, "stub: docker failed")
		require.ErrorContains(t, err, "stub: msb failed")
	})

	t.Run("saves a leftover instructions snapshot to the tool's file once the runtime is torn down", func(t *testing.T) {
		// Arrange
		stubRunTempDir(t)
		toolHome := t.TempDir()
		claude := toolConfig("claude")
		require.NoError(t, setupToolState(claude, toolHome))
		c := newTestRunConfig(t)
		c.Homes.Tool = toolHome
		mountSpec, err := newTestService(&dockertest.Fake{}, nil).prepareInstructions(c, testRunID, "generated block")
		require.NoError(t, err)
		snapshotPath := parseMounts(t, "", mountSpec)[0].Source
		var snapshotAtTeardown bool
		d := &dockertest.Fake{TeardownFn: func(string, sandbox.RunID) error {
			_, statErr := os.Stat(snapshotPath)
			snapshotAtTeardown = statErr == nil
			return nil
		}}
		run := sandbox.RunRef{
			ID:               testRunID,
			Runtime:          sandbox.RuntimeDocker,
			ToolHome:         toolHome,
			InstructionsFile: claude.Runtime.InstructionsFile,
		}

		// Act
		err = newTestService(d, nil).Teardown(run)

		// Assert
		require.NoError(t, err)
		assert.True(t, snapshotAtTeardown)
		assert.NoDirExists(t, sandbox.RunTempDir(testRunID))
	})
}

func Test_Service_startRun(t *testing.T) {
	t.Run("spawns the run's watchdog before creating its temp dir", func(t *testing.T) {
		// Arrange
		t.Setenv("TMPDIR", t.TempDir())
		c := newTestRunConfig(t)
		c.Runtime.Name = sandbox.RuntimeDocker
		var dirAtSpawn bool
		w := &fakeWatchdog{onSpawn: func(run sandbox.RunRef) {
			_, err := os.Stat(sandbox.RunTempDir(run.ID))
			dirAtSpawn = err == nil
		}}
		svc := newTestService(&dockertest.Fake{}, nil)
		svc.watchdog = w

		// Act
		run, err := svc.startRun(c, true)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, sandbox.RunRef{
			ID:               run.ID,
			Runtime:          sandbox.RuntimeDocker,
			ToolHome:         c.Homes.Tool,
			InstructionsFile: c.Tool.Runtime.InstructionsFile,
		}, run)
		assert.Equal(t, []sandbox.RunRef{run}, w.spawned)
		assert.False(t, dirAtSpawn)
		assert.DirExists(t, sandbox.RunTempDir(run.ID))
	})

	t.Run("an unwatched run spawns none", func(t *testing.T) {
		// Arrange
		t.Setenv("TMPDIR", t.TempDir())
		w := &fakeWatchdog{}
		svc := newTestService(&dockertest.Fake{}, nil)
		svc.watchdog = w

		// Act
		run, err := svc.startRun(newTestRunConfig(t), false)

		// Assert
		require.NoError(t, err)
		assert.Empty(t, w.spawned)
		assert.DirExists(t, sandbox.RunTempDir(run.ID))
	})

	t.Run("a failed spawn only warns", func(t *testing.T) {
		// Arrange
		errOut := iostreamstest.StubErr(t)
		t.Setenv("TMPDIR", t.TempDir())
		w := &fakeWatchdog{err: errors.New("stub: spawn failed")}
		svc := newTestService(&dockertest.Fake{}, nil)
		svc.watchdog = w

		// Act
		run, err := svc.startRun(newTestRunConfig(t), true)

		// Assert
		require.NoError(t, err)
		assert.DirExists(t, sandbox.RunTempDir(run.ID))
		assert.Contains(t, errOut.String(), "stub: spawn failed")
	})
}
