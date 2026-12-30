package update

import (
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agentichome/agentichometest"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestService_DryRun(t *testing.T) {
	t.Run("prints each target's labelled dockerfile with its options, without building", func(t *testing.T) {
		// Arrange
		d := &dockertest.Fake{}
		built := stubBuilds(d, nil)
		errOut := iostreamstest.StubErr(t)
		plan := Plan{Targets: []Target{
			{Tool: claudeTool(), Image: "agentic-claude", Opts: toolimage.BuildOptions{BaseOverride: []string{"java"}}},
		}}

		// Act
		var err error
		out := iostreamstest.CaptureOut(t, func() { err = newTestService(t, d, &fakeUpstream{}).DryRun(plan) })

		// Assert
		require.NoError(t, err)
		assert.Contains(t, out, "temurin")
		assert.Equal(t, "agentic: claude Dockerfile:\n\n", errOut.String())
		assert.Empty(t, built.images)
	})
}

func TestService_Resolve(t *testing.T) {
	t.Run("all scope resolves every image of the tool", func(t *testing.T) {
		// Arrange
		var capturedFilters []docker.ImageFilter
		d := &dockertest.Fake{ListAllImagesFn: func(filters ...docker.ImageFilter) ([]*docker.ImageInfo, error) {
			capturedFilters = filters
			return []*docker.ImageInfo{
				{Image: "agentic-claude", Namespace: "agentic", Tool: "claude"},
			}, nil
		}}

		// Act
		req := Request{
			Scope:        Scope{All: true, Tool: "claude"},
			PullExplicit: true,
			Project:      agenticrc.Project{Config: &agenticrc.Config{}},
		}
		plan, err := newTestService(t, d, &fakeUpstream{}).Resolve(req, &agentichometest.Approver{})

		// Assert
		require.NoError(t, err)
		require.Len(t, plan.Targets, 1)
		assert.Equal(t, []docker.ImageFilter{docker.ToolFilter("claude")}, capturedFilters)
	})

	t.Run("single tool scope resolves that tool in the approved config's namespace", func(t *testing.T) {
		// Arrange
		req := Request{
			Scope:        Scope{Tool: "claude"},
			PullExplicit: true,
			Project:      agenticrc.Project{Config: &agenticrc.Config{Namespace: "example"}},
		}

		// Act
		plan, err := newTestService(t, &dockertest.Fake{}, &fakeUpstream{}).Resolve(req, &agentichometest.Approver{})

		// Assert
		require.NoError(t, err)
		require.Len(t, plan.Targets, 1)
		assert.Equal(t, "claude", plan.Targets[0].Tool.Name)
		assert.Equal(t, "example-claude", plan.Targets[0].Image)
	})

	t.Run("a project tool resolves with its definition", func(t *testing.T) {
		// Arrange
		defined := projectTool()
		req := Request{
			Scope:   Scope{Tool: "testtool"},
			Project: agenticrc.Project{Config: &agenticrc.Config{Tools: []agenticrc.Tool{defined}}},
		}
		svc := newTestService(t, &dockertest.Fake{}, &fakeUpstream{})

		// Act
		plan, err := svc.Resolve(req, &agentichometest.Approver{})

		// Assert
		require.NoError(t, err)
		require.Len(t, plan.Targets, 1)
		assert.Equal(t, "agentic-testtool", plan.Targets[0].Image)
		assert.Equal(t, tools.FromConfig(defined), plan.Targets[0].Tool)
		assert.Equal(t, &defined, plan.Targets[0].Defined)
	})

	t.Run("refused build settings stop the update", func(t *testing.T) {
		// Arrange
		layer := agentichometest.CustomInstallLayer(t)
		req := Request{
			Scope:   Scope{Tool: "claude"},
			Project: agenticrc.Project{Layers: []agenticrc.Layer{layer}, Config: layer.Config},
		}

		// Act
		_, err := newTestService(t, &dockertest.Fake{}, &fakeUpstream{}).Resolve(req, agentichometest.Refusing())

		// Assert
		require.EqualError(t, err, "settings not approved")
	})

	t.Run("a refused approval returns before any image or option is derived", func(t *testing.T) {
		// Arrange
		d := &dockertest.Fake{
			InspectImageFn: func(string) (*docker.ImageInfo, error) {
				t.Fatal("inspected an image before approval")
				return nil, nil
			},
			ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
				t.Fatal("listed images before approval")
				return nil, nil
			},
		}
		layer := agentichometest.CustomInstallLayer(t)
		req := Request{
			Scope:   Scope{Tool: "nonexistent"},
			Project: agenticrc.Project{Layers: []agenticrc.Layer{layer}, Config: layer.Config},
		}

		// Act
		_, err := newTestService(t, d, &fakeUpstream{}).Resolve(req, agentichometest.Refusing())

		// Assert
		require.EqualError(t, err, "settings not approved", "the unknown tool's image name is never derived")
	})

	for _, tc := range []struct {
		name    string
		scope   Scope
		wantErr string
	}{
		{
			name:    "is refused before the approval prompt when updated",
			scope:   Scope{Tool: "claude"},
			wantErr: `tool "claude" is built in and can't be redefined`,
		},
		{
			name:  "is ignored when another tool is updated",
			scope: Scope{Tool: "copilot"},
		},
		{
			name:  "is ignored by an update of all images",
			scope: Scope{All: true},
		},
	} {
		t.Run("a project tool under a built-in name "+tc.name, func(t *testing.T) {
			// Arrange
			logs := iostreamstest.StubErr(t)
			redefined := projectTool()
			redefined.Name = "claude"
			rc := &agenticrc.Config{Tools: []agenticrc.Tool{redefined}}
			req := Request{
				Scope: tc.scope,
				Project: agenticrc.Project{
					Layers: []agenticrc.Layer{{Path: "/example.test/.agenticrc.toml", Config: rc}},
					Config: rc,
				},
			}
			approver := &agentichometest.Approver{}
			if tc.wantErr != "" {
				approver = agentichometest.Refusing()
			}
			svc := newTestService(t, &dockertest.Fake{}, &fakeUpstream{})

			// Act
			_, err := svc.Resolve(req, approver)

			// Assert
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Contains(t, logs.String(), `warning: project tools skipped: tool "claude" is built in and can't be redefined`)
		})
	}

	t.Run("a disallowed tool is refused before the approval prompt", func(t *testing.T) {
		// Arrange
		rc := &agenticrc.Config{Run: agenticrc.Run{AllowedTools: agenticrc.ToolList{"copilot"}}}
		req := Request{
			Scope: Scope{Tool: "claude"},
			Project: agenticrc.Project{
				Layers: []agenticrc.Layer{{Path: "/example.test/.agenticrc.toml", Config: rc}},
				Config: rc,
			},
		}
		svc := newTestService(t, &dockertest.Fake{}, &fakeUpstream{})

		// Act
		_, err := svc.Resolve(req, agentichometest.Refusing())

		// Assert
		require.ErrorContains(t, err, "claude is not allowed here")
	})

	t.Run("an unknown base is refused before the approval prompt", func(t *testing.T) {
		// Arrange
		defined := projectTool()
		defined.Build.Bases = []string{"ruby"}
		rc := &agenticrc.Config{Tools: []agenticrc.Tool{defined}}
		req := Request{
			Scope: Scope{Tool: projectTool().Name},
			Project: agenticrc.Project{
				Layers: []agenticrc.Layer{{Path: "/example.test/.agenticrc.toml", Config: rc}},
				Config: rc,
			},
		}
		svc := newTestService(t, &dockertest.Fake{}, &fakeUpstream{})

		// Act
		_, err := svc.Resolve(req, agentichometest.Refusing())

		// Assert
		require.ErrorContains(t, err, `unknown base "ruby"`)
	})
}

func TestService_Apply(t *testing.T) {
	plan := Plan{Targets: []Target{
		{Tool: claudeTool(), Image: "agentic-claude"},
		{Tool: claudeTool(), Image: "work-claude"},
	}}

	t.Run("every target builds with one cache bust, then prunes and records the check", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		pruned := false
		d := &dockertest.Fake{PruneImagesFn: func() (string, error) { pruned = true; return "", nil }}
		built := stubBuilds(d, nil)
		svc := New(d, &fakeUpstream{}, builtinRegistry(), layers.Builtin(), home)

		// Act
		var err error
		iostreamstest.CaptureErr(t, func() { err = svc.Apply(plan) })

		// Assert - one value lets Docker reuse the tool stage for the second namespace
		require.NoError(t, err)
		require.Len(t, built.opts, 2)
		assert.NotEmpty(t, built.opts[0].CacheBust)
		assert.Equal(t, built.opts[0].CacheBust, built.opts[1].CacheBust)
		assert.Equal(t, docker.AptRefresh(7*24*time.Hour), built.opts[0].AptRefresh)
		assert.True(t, pruned)
		state, err := agentichome.LoadState(home)
		require.NoError(t, err)
		assert.Contains(t, state.LastToolVersionCheck, "claude")
	})

	t.Run("remembers a rebuilt project tool", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		defined := projectTool()
		toolPlan := Plan{Targets: []Target{{Tool: tools.FromConfig(defined), Image: "agentic-testtool", Defined: &defined}}}
		svc := New(&dockertest.Fake{}, &fakeUpstream{}, builtinRegistry(), layers.Builtin(), home)

		// Act
		var err error
		iostreamstest.CaptureErr(t, func() { err = svc.Apply(toolPlan) })

		// Assert
		require.NoError(t, err)
		stored, err := agentichome.LoadCustomTools(home)
		require.NoError(t, err)
		assert.Equal(t, []agenticrc.Tool{defined}, stored)
	})

	t.Run("a failed target is named in the error, and the others still build", func(t *testing.T) {
		// Arrange
		logs := iostreamstest.StubErr(t)
		home := t.TempDir()
		pruned := false
		var built []string
		d := &dockertest.Fake{
			PruneImagesFn: func() (string, error) { pruned = true; return "", nil },
			BuildToolFn: func(_ tools.Tool, image string, _ toolimage.BuildOptions) error {
				if image == "agentic-testtool" {
					return errors.New("build failed")
				}
				built = append(built, image)
				return nil
			},
		}
		defined := projectTool()
		failing := Plan{Targets: []Target{
			{Tool: tools.FromConfig(defined), Image: "agentic-testtool", Defined: &defined},
			{Tool: claudeTool(), Image: "agentic-claude"},
			{Tool: tools.Tool{Name: "copilot"}, Image: "agentic-copilot"},
		}}
		svc := New(d, &fakeUpstream{}, builtinRegistry(), layers.Builtin(), home)

		// Act
		err := svc.Apply(failing)

		// Assert
		require.EqualError(t, err, "update failed for agentic-testtool")
		assert.Contains(t, logs.String(), "warning: agentic-testtool: build failed\n")
		assert.Equal(t, []string{"agentic-claude", "agentic-copilot"}, built)
		assert.True(t, pruned)
		state, err := agentichome.LoadState(home)
		require.NoError(t, err)
		recorded := slices.Sorted(maps.Keys(state.LastToolVersionCheck))
		assert.Equal(t, []string{"claude", "copilot"}, recorded)
		stored, err := agentichome.LoadCustomTools(home)
		require.NoError(t, err)
		assert.Empty(t, stored)
	})

	t.Run("a lone failed target returns its own error", func(t *testing.T) {
		// Arrange
		iostreamstest.StubErr(t)
		errBuild := errors.New("no space")
		d := &dockertest.Fake{}
		stubBuilds(d, errBuild)
		lone := Plan{Targets: plan.Targets[:1]}
		svc := New(d, &fakeUpstream{}, builtinRegistry(), layers.Builtin(), t.TempDir())

		// Act
		err := svc.Apply(lone)

		// Assert
		assert.Equal(t, errBuild, err)
	})
}
