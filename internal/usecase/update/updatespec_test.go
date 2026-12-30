package update

import (
	"errors"
	"maps"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agentichome/agentichometest"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/image/versions"
	"github.com/dylanvgils/agentic-cli/internal/infra/buildinfo"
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

func Test_resolveTool(t *testing.T) {
	t.Run("unbuilt tool is included", func(t *testing.T) {
		// Arrange
		svc := newTestService(t, &dockertest.Fake{}, &fakeUpstream{})

		// Act
		target, err := svc.resolveTool("claude", "agentic", &agenticrc.Config{}, toolimage.BuildOptions{}, true)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, Target{Tool: claudeTool(), Image: "agentic-claude"}, target)
	})

	t.Run("built tool recovers its build options and throttles a recent pull", func(t *testing.T) {
		// Arrange
		fresh := time.Now().UTC().Format(time.RFC3339)
		d := &dockertest.Fake{InspectImageFn: dockertest.InspectReturns(&docker.ImageInfo{Apt: "make", Pulled: fresh}, nil)}

		// Act
		target, err := newTestService(t, d, &fakeUpstream{}).resolveTool("claude", "agentic", &agenticrc.Config{}, toolimage.BuildOptions{
			Pull: true,
		}, false)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"make"}, target.Opts.AptPackages)
		assert.False(t, target.Opts.Pull)
	})

	t.Run("inspect error propagates", func(t *testing.T) {
		// Arrange
		d := &dockertest.Fake{InspectImageFn: dockertest.InspectReturns(nil, errors.New("daemon not running"))}

		// Act
		_, err := newTestService(t, d, &fakeUpstream{}).resolveTool("claude", "agentic", &agenticrc.Config{}, toolimage.BuildOptions{}, true)

		// Assert
		assert.ErrorContains(t, err, "daemon not running")
	})

	t.Run("unknown tool returns an error", func(t *testing.T) {
		// Arrange
		svc := newTestService(t, &dockertest.Fake{}, &fakeUpstream{})

		// Act
		_, err := svc.resolveTool("nonexistent", "agentic", &agenticrc.Config{}, toolimage.BuildOptions{}, true)

		// Assert
		assert.ErrorContains(t, err, "unknown tool")
	})
}

func Test_resolveAll(t *testing.T) {
	t.Run("skips images that are not updatable tools", func(t *testing.T) {
		// Arrange
		d := &dockertest.Fake{ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
			return []*docker.ImageInfo{
				{Image: "agentic-base", Namespace: "agentic", Tool: ""},
				{Image: "agentic-proxy", Tool: "proxy"},
				{Image: "agentic-claude", Namespace: "agentic", Tool: "claude"},
			}, nil
		}}

		// Act
		plan, err := newTestService(t, d, &fakeUpstream{}).resolveAll("", toolimage.BuildOptions{}, true)

		// Assert
		require.NoError(t, err)
		require.Len(t, plan.Targets, 1)
		assert.Equal(t, "agentic-claude", plan.Targets[0].Image)
	})

	t.Run("each image keeps its own definition, and one without a stored one is skipped", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		first := projectTool()
		second := projectTool()
		second.Install.URL = "https://example.test/other.sh"
		require.NoError(t, agentichome.SaveCustomTool(home, first))
		require.NoError(t, agentichome.SaveCustomTool(home, second))
		d := &dockertest.Fake{ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
			return []*docker.ImageInfo{
				{
					Image:          "pa-testtool",
					Namespace:      "pa",
					Tool:           "testtool",
					DefinitionHash: agentichome.CustomToolHash(first),
				},
				{
					Image:          "pb-testtool",
					Namespace:      "pb",
					Tool:           "testtool",
					DefinitionHash: agentichome.CustomToolHash(second),
				},
				{Image: "old-testtool", Namespace: "old", Tool: "testtool"},
				{Image: "agentic-claude", Namespace: "agentic", Tool: "claude"},
			}, nil
		}}
		svc := New(d, &fakeUpstream{}, builtinRegistry(), layers.Builtin(), home)

		// Act
		var plan Plan
		var err error
		out := iostreamstest.CaptureErr(t, func() { plan, err = svc.resolveAll("", toolimage.BuildOptions{}, true) })

		// Assert
		require.NoError(t, err)
		require.Len(t, plan.Targets, 3)
		assert.Equal(t, tools.FromConfig(first), plan.Targets[0].Tool)
		assert.Equal(t, tools.FromConfig(second), plan.Targets[1].Tool)
		assert.Equal(t, claudeTool(), plan.Targets[2].Tool)
		assert.Equal(t, "agentic: warning: skipping old-testtool: no stored definition of testtool for this image: "+
			"run agentic build testtool in the project that defines it\n", out)
	})

	t.Run("a tool agentic.json disallows is skipped with one warning", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		path := agentichome.ConfigFile(home)
		require.NoError(t, os.WriteFile(path, []byte(`{"allowed_tools": ["claude"]}`), 0o600))
		d := &dockertest.Fake{ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
			return []*docker.ImageInfo{
				{Image: "agentic-copilot", Namespace: "agentic", Tool: "copilot"},
				{Image: "work-copilot", Namespace: "work", Tool: "copilot"},
				{Image: "agentic-claude", Namespace: "agentic", Tool: "claude"},
			}, nil
		}}
		logs := iostreamstest.StubErr(t)
		svc := New(d, &fakeUpstream{}, builtinRegistry(), layers.Builtin(), home)

		// Act
		plan, err := svc.resolveAll("", toolimage.BuildOptions{}, true)

		// Assert
		require.NoError(t, err)
		require.Len(t, plan.Targets, 1)
		assert.Equal(t, "agentic-claude", plan.Targets[0].Image)
		assert.True(t, plan.Skipped)
		assert.Equal(t, "agentic: warning: skipping copilot: not in allowed_tools of "+path+"\n", logs.String())
	})

	t.Run("each image keeps its own recovered options", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		helmHash := storeCustomInstalls(t, home, agenticrc.CustomInstall{Name: "helm", Run: []string{"echo helm"}})
		d := &dockertest.Fake{ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
			return []*docker.ImageInfo{
				{Image: "agentic-claude", Namespace: "agentic", Tool: "claude", Apt: "make,gcc"},
				{
					Image:              "work-claude",
					Namespace:          "work",
					Tool:               "claude",
					Apt:                "cmake",
					CustomInstalls:     "helm",
					CustomInstallsHash: helmHash,
				},
			}, nil
		}}
		opts := toolimage.BuildOptions{
			CustomInstalls: []agenticrc.CustomInstall{{Name: "golangci-lint", Run: []string{"echo lint"}}},
		}

		// Act
		plan, err := New(d, &fakeUpstream{}, builtinRegistry(), layers.Builtin(), home).resolveAll("", opts, true)

		// Assert - the cwd config's golangci-lint isn't added to either image
		require.NoError(t, err)
		require.Len(t, plan.Targets, 2)
		assert.Equal(t, []string{"make", "gcc"}, plan.Targets[0].Opts.AptPackages)
		assert.Empty(t, plan.Targets[0].Opts.CustomInstalls)
		assert.Equal(t, []string{"cmake"}, plan.Targets[1].Opts.AptPackages)
		assert.Equal(t, []agenticrc.CustomInstall{{Name: "helm", Run: []string{"echo helm"}}}, plan.Targets[1].Opts.CustomInstalls)
	})

	t.Run("list error propagates", func(t *testing.T) {
		// Arrange
		d := &dockertest.Fake{ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
			return nil, errors.New("docker daemon not running")
		}}

		// Act
		_, err := newTestService(t, d, &fakeUpstream{}).resolveAll("", toolimage.BuildOptions{}, true)

		// Assert
		assert.ErrorContains(t, err, "docker daemon not running")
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

		// Act
		var err error
		iostreamstest.CaptureErr(t, func() { err = New(d, &fakeUpstream{}, builtinRegistry(), layers.Builtin(), home).Apply(plan) })

		// Assert - one value lets Docker reuse the tool stage for the second namespace
		require.NoError(t, err)
		require.Len(t, built.opts, 2)
		assert.NotEmpty(t, built.opts[0].CacheBust)
		assert.Equal(t, built.opts[0].CacheBust, built.opts[1].CacheBust)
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

func Test_Service_apply(t *testing.T) {
	baseLayers := layers.BuildLayers(nil)
	currentVersions := docker.VersionArgsLabel(layers.Builtin(), baseLayers, nil)
	built := &docker.ImageInfo{
		Version:      "1.0.0",
		VersionArgs:  currentVersions,
		CLIVersion:   buildinfo.Version,
		AptRefreshed: docker.NewAptRefresh(),
	}
	oldApt := *built
	oldApt.AptRefreshed = "2020-01-01T00:00:00Z"
	staleLayers := &docker.ImageInfo{
		Version:      "1.0.0",
		VersionArgs:  layers.BaseName + "@0-old",
		CLIVersion:   buildinfo.Version,
		AptRefreshed: docker.NewAptRefresh(),
	}
	otherDefinition := &docker.ImageInfo{
		Version:        "1.0.0",
		VersionArgs:    currentVersions,
		CLIVersion:     buildinfo.Version,
		AptRefreshed:   docker.NewAptRefresh(),
		DefinitionHash: "test-hash",
	}

	for _, tc := range []struct {
		name     string
		info     *docker.ImageInfo
		upstream fakeUpstream
		opts     toolimage.BuildOptions
		want     string
	}{
		{
			name: "nothing but the image for an unbuilt tool",
			want: "=> agentic-claude\n",
		},
		{
			name:     "the version first, then overrides, then layers",
			info:     staleLayers,
			upstream: fakeUpstream{latest: "1.0.0"},
			opts:     toolimage.BuildOptions{AptPackages: []string{"curl"}},
			want: "=> agentic-claude\n   version: 1.0.0 (up to date)\n   apt: curl\n" +
				"   layers:\n     debian: 0-old -> " + versions.Defaults().Debian + "\n",
		},
	} {
		t.Run("reports "+tc.name, func(t *testing.T) {
			// Arrange
			d := &dockertest.Fake{InspectImageFn: dockertest.InspectReturns(tc.info, nil)}
			svc := newTestService(t, d, &tc.upstream)

			// Act
			var err error
			out := iostreamstest.CaptureErr(t, func() { err = svc.apply(claudeTarget(tc.opts)) })

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, out)
		})
	}

	for _, tc := range []struct {
		name          string
		info          *docker.ImageInfo
		inspectErr    error
		upstream      fakeUpstream
		wantRestamp   bool
		wantUpstreams int
	}{
		{
			name:          "up-to-date image is restamped instead of rebuilt",
			info:          built,
			upstream:      fakeUpstream{latest: "1.0.0"},
			wantRestamp:   true,
			wantUpstreams: 1,
		},
		{
			name:          "up-to-date image with old apt packages rebuilds",
			info:          &oldApt,
			upstream:      fakeUpstream{latest: "1.0.0"},
			wantUpstreams: 1,
		},
		{
			name:          "up-to-date image with another definition rebuilds",
			info:          otherDefinition,
			upstream:      fakeUpstream{latest: "1.0.0"},
			wantUpstreams: 1,
		},
		{
			name:          "up-to-date tool with other layer versions rebuilds",
			info:          staleLayers,
			upstream:      fakeUpstream{latest: "1.0.0"},
			wantUpstreams: 1,
		},
		{
			name:          "newer upstream version rebuilds",
			info:          built,
			upstream:      fakeUpstream{latest: "2.0.0"},
			wantUpstreams: 1,
		},
		{
			name:          "inconclusive upstream check rebuilds",
			info:          built,
			wantUpstreams: 1,
		},
		{
			name:       "inspect error rebuilds without checking upstream",
			info:       built,
			inspectErr: errors.New("docker daemon unreachable"),
			upstream:   fakeUpstream{latest: "1.0.0"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			restamped := false
			d := &dockertest.Fake{
				InspectImageFn: dockertest.InspectReturns(tc.info, tc.inspectErr),
				RestampImageFn: func(string, docker.ImageInfo) error { restamped = true; return nil },
			}
			builds := stubBuilds(d, nil)

			// Act
			var err error
			iostreamstest.CaptureErr(t, func() {
				err = newTestService(t, d, &tc.upstream).apply(claudeTarget(toolimage.BuildOptions{}))
			})

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.wantRestamp, restamped)
			assert.Equal(t, !tc.wantRestamp, len(builds.images) == 1)
			assert.Equal(t, tc.wantUpstreams, tc.upstream.calls)
		})
	}

	for _, tc := range []struct {
		name     string
		cli      string
		apt      []string
		wantBust string
	}{
		{
			name:     "a new apt package rebuilds an up-to-date tool with a new cache bust",
			cli:      buildinfo.Version,
			apt:      []string{"make"},
			wantBust: "shared",
		},
		{
			name:     "another CLI version rebuilds an up-to-date tool with its recorded cache bust",
			cli:      "0-old",
			wantBust: "recorded",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			info := *built
			info.CLIVersion = tc.cli
			info.CacheBust = "recorded"
			info.Pulled = "2026-08-21T07:18:37Z"
			d := &dockertest.Fake{InspectImageFn: dockertest.InspectReturns(&info, nil)}
			builds := stubBuilds(d, nil)
			target := claudeTarget(toolimage.BuildOptions{
				AptPackages: tc.apt,
				CacheBust:   "shared",
			})

			// Act
			var err error
			iostreamstest.CaptureErr(t, func() {
				err = newTestService(t, d, &fakeUpstream{latest: "1.0.0"}).apply(target)
			})

			// Assert
			require.NoError(t, err)
			require.Len(t, builds.opts, 1)
			assert.Equal(t, tc.apt, builds.opts[0].AptPackages)
			assert.Equal(t, tc.wantBust, builds.opts[0].CacheBust)
			assert.Equal(t, info.Pulled, builds.opts[0].Pulled)
		})
	}

	t.Run("a new version of the tool's own base rebuilds", func(t *testing.T) {
		// Arrange
		current := docker.VersionArgsLabel(layers.Builtin(), []string{layers.BaseName}, nil)
		info := *built
		info.VersionArgs = current + ",node@0-old"
		d := &dockertest.Fake{InspectImageFn: dockertest.InspectReturns(&info, nil)}
		builds := stubBuilds(d, nil)
		target := claudeTarget(toolimage.BuildOptions{})
		target.Tool.Build.Extras = []string{"node"}

		// Act
		var err error
		out := iostreamstest.CaptureErr(t, func() {
			err = newTestService(t, d, &fakeUpstream{latest: "1.0.0"}).apply(target)
		})

		// Assert
		require.NoError(t, err)
		assert.Contains(t, out, "node: 0-old -> ")
		assert.Len(t, builds.images, 1)
	})

	t.Run("build error propagates", func(t *testing.T) {
		// Arrange
		d := &dockertest.Fake{InspectImageFn: dockertest.InspectReturns(built, nil)}
		stubBuilds(d, errors.New("docker daemon not running"))

		// Act
		var err error
		iostreamstest.CaptureErr(t, func() {
			err = newTestService(t, d, &fakeUpstream{}).apply(claudeTarget(toolimage.BuildOptions{}))
		})

		// Assert
		assert.ErrorContains(t, err, "docker daemon not running")
	})
}

func Test_Service_aptRefresh(t *testing.T) {
	threeDaysAgo := time.Now().Add(-72 * time.Hour).UTC().Format(time.RFC3339)

	for _, tc := range []struct {
		name   string
		config string
		info   *docker.ImageInfo
		opts   toolimage.BuildOptions
		want   string
	}{
		{
			name: "keeps a day within the default age",
			info: &docker.ImageInfo{AptRefreshed: threeDaysAgo},
			want: threeDaysAgo,
		},
		{
			name:   "is today after agentic.json's age",
			config: `{"apt_refresh_days":2}`,
			info:   &docker.ImageInfo{AptRefreshed: threeDaysAgo},
			want:   docker.NewAptRefresh(),
		},
		{
			name: "is today with no-cache",
			info: &docker.ImageInfo{AptRefreshed: threeDaysAgo},
			opts: toolimage.BuildOptions{NoCache: true},
			want: docker.NewAptRefresh(),
		},
		{
			name: "is today without an image",
			want: docker.NewAptRefresh(),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			svc := newTestService(t, &dockertest.Fake{}, &fakeUpstream{})
			if tc.config != "" {
				path := agentichome.ConfigFile(svc.home)
				require.NoError(t, os.WriteFile(path, []byte(tc.config), 0o600))
			}

			// Act
			got, err := svc.aptRefresh(tc.info, tc.opts)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func Test_Service_toolUpToDate(t *testing.T) {
	built := &docker.ImageInfo{Version: "1.0.0"}

	for _, tc := range []struct {
		name     string
		info     *docker.ImageInfo
		upstream fakeUpstream
		want     bool
		wantLog  string
	}{
		{
			name: "an unbuilt tool isn't up to date",
		},
		{
			name:     "a newer upstream version",
			info:     built,
			upstream: fakeUpstream{latest: "2.0.0"},
			wantLog:  "   version: 1.0.0 -> 2.0.0\n",
		},
		{
			name:     "the upstream version",
			info:     built,
			upstream: fakeUpstream{latest: "1.0.0"},
			want:     true,
			wantLog:  "   version: 1.0.0 (up to date)\n",
		},
		{
			name: "an inconclusive upstream check isn't up to date",
			info: built,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			svc := newTestService(t, &dockertest.Fake{}, &tc.upstream)

			// Act
			var result bool
			out := iostreamstest.CaptureErr(t, func() { result = svc.toolUpToDate(claudeTool(), tc.info) })

			// Assert
			assert.Equal(t, tc.want, result)
			assert.Equal(t, tc.wantLog, out)
		})
	}
}

func Test_Service_applyRecovered(t *testing.T) {
	rc := &agenticrc.Config{
		Build: agenticrc.Build{CustomInstalls: []agenticrc.CustomInstall{{Name: "helm", Run: []string{"true"}}}},
	}
	project := agenticrc.Project{Config: rc}

	t.Run("custom installs come from the built image, not rc", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		lintHash := storeCustomInstalls(t, home, agenticrc.CustomInstall{Name: "golangci-lint", Run: []string{"echo lint"}})
		d := &dockertest.Fake{
			InspectImageFn: dockertest.InspectReturns(&docker.ImageInfo{
				CustomInstalls:     "golangci-lint",
				CustomInstallsHash: lintHash,
			}, nil),
		}
		built := stubBuilds(d, nil)

		// Act
		var err error
		iostreamstest.CaptureErr(t, func() {
			err = New(d, &fakeUpstream{}, builtinRegistry(), layers.Builtin(), home).applyRecovered("claude", "agentic-claude", project, &agentichometest.Approver{})
		})

		// Assert
		require.NoError(t, err)
		require.Len(t, built.opts, 1)
		assert.Equal(t, []agenticrc.CustomInstall{
			{Name: "golangci-lint", Run: []string{"echo lint"}},
		}, built.opts[0].CustomInstalls)
	})

	t.Run("missing image builds with the rc's custom installs", func(t *testing.T) {
		// Arrange
		d := &dockertest.Fake{}
		built := stubBuilds(d, nil)
		svc := newTestService(t, d, &fakeUpstream{})

		// Act
		var err error
		iostreamstest.CaptureErr(t, func() {
			err = svc.applyRecovered("claude", "agentic-claude", project, &agentichometest.Approver{})
		})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"agentic-claude"}, built.images)
		assert.Equal(t, rc.Build.CustomInstalls, built.opts[0].CustomInstalls)
	})

	t.Run("build error propagates", func(t *testing.T) {
		// Arrange
		d := &dockertest.Fake{}
		stubBuilds(d, errors.New("build failed"))
		svc := newTestService(t, d, &fakeUpstream{})

		// Act
		var err error
		iostreamstest.CaptureErr(t, func() {
			err = svc.applyRecovered("claude", "agentic-claude", project, &agentichometest.Approver{})
		})

		// Assert
		assert.ErrorContains(t, err, "build failed")
	})

	t.Run("refused build settings stop the update before building", func(t *testing.T) {
		// Arrange
		d := &dockertest.Fake{}
		built := stubBuilds(d, nil)
		layer := agentichometest.CustomInstallLayer(t)
		refused := agenticrc.Project{Layers: []agenticrc.Layer{layer}, Config: layer.Config}
		svc := newTestService(t, d, &fakeUpstream{})

		// Act
		err := svc.applyRecovered("claude", "agentic-claude", refused, agentichometest.Refusing())

		// Assert
		require.EqualError(t, err, "settings not approved")
		assert.Empty(t, built.images)
	})
}

func Test_rebuild(t *testing.T) {
	t.Run("stores custom installs again when a prune removed them during the build", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		installs := []agenticrc.CustomInstall{{Name: "helm", Run: []string{"echo helm"}}}
		hash := agentichome.CustomInstallsHash(installs)
		d := &dockertest.Fake{BuildToolFn: func(tools.Tool, string, toolimage.BuildOptions) error {
			return agentichome.RemoveCustomInstalls(home, hash)
		}}
		svc := New(d, &fakeUpstream{}, builtinRegistry(), layers.Builtin(), home)
		opts := toolimage.BuildOptions{CustomInstalls: installs}

		// Act
		err := svc.rebuild(claudeTarget(opts), nil, false)

		// Assert
		require.NoError(t, err)
		_, ok := agentichome.LoadCustomInstalls(home, hash)
		assert.True(t, ok)
	})

	t.Run("stores custom installs before building", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		installs := []agenticrc.CustomInstall{{Name: "helm", Run: []string{"echo helm"}}}
		svc := New(&dockertest.Fake{}, &fakeUpstream{}, builtinRegistry(), layers.Builtin(), home)
		opts := toolimage.BuildOptions{CustomInstalls: installs}

		// Act
		err := svc.rebuild(claudeTarget(opts), nil, false)

		// Assert
		require.NoError(t, err)
		stored, ok := agentichome.LoadCustomInstalls(home, agentichome.CustomInstallsHash(installs))
		assert.True(t, ok)
		assert.Equal(t, installs, stored)
	})

	t.Run("recovers base and apt packages from the labels", func(t *testing.T) {
		// Arrange
		d := &dockertest.Fake{}
		built := stubBuilds(d, nil)
		info := &docker.ImageInfo{
			Base:           "node@24.0.0,java@21.0.1",
			RequestedBases: "java",
			Apt:            "make",
		}

		// Act
		err := newTestService(t, d, &fakeUpstream{}).rebuild(claudeTarget(toolimage.BuildOptions{}), info, false)

		// Assert
		require.NoError(t, err)
		require.Len(t, built.opts, 1)
		assert.Equal(t, []string{"java"}, built.opts[0].BaseOverride)
		assert.Equal(t, []string{"make"}, built.opts[0].AptPackages)
	})

	for _, tc := range []struct {
		name       string
		info       *docker.ImageInfo
		userApt    []string
		wantVerify bool
	}{
		{name: "skips apt verification without user packages", info: &docker.ImageInfo{Apt: "make"}},
		{
			name:    "skips apt verification when the image has every user package",
			info:    &docker.ImageInfo{Apt: "make,gcc"},
			userApt: []string{"make"},
		},
		{
			name:       "verifies apt when a user package is new to the image",
			info:       &docker.ImageInfo{Apt: "make"},
			userApt:    []string{"gcc"},
			wantVerify: true,
		},
		{name: "verifies apt for a user package on an unbuilt image", userApt: []string{"gcc"}, wantVerify: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			d := &dockertest.Fake{}
			built := stubBuilds(d, nil)
			target := claudeTarget(toolimage.BuildOptions{AptPackages: tc.userApt})

			// Act
			err := newTestService(t, d, &fakeUpstream{}).rebuild(target, tc.info, false)

			// Assert
			require.NoError(t, err)
			require.Len(t, built.opts, 1)
			assert.Equal(t, tc.wantVerify, built.opts[0].VerifyApt)
		})
	}

	t.Run("up-to-date image is restamped with its labels instead of rebuilt", func(t *testing.T) {
		// Arrange
		var restamped *docker.ImageInfo
		d := &dockertest.Fake{RestampImageFn: func(_ string, info docker.ImageInfo) error { restamped = &info; return nil }}
		built := stubBuilds(d, nil)
		info := &docker.ImageInfo{Version: "1.2.3", Apt: "make,gcc"}

		// Act
		err := newTestService(t, d, &fakeUpstream{}).rebuild(claudeTarget(toolimage.BuildOptions{}), info, true)

		// Assert
		require.NoError(t, err)
		assert.Empty(t, built.images)
		require.NotNil(t, restamped)
		assert.Equal(t, *info, *restamped)
	})

	for _, tc := range []struct {
		name         string
		current      bool
		pullErr      error
		wantRestamp  bool
		wantRebuilds int
		wantErr      string
		wantOut      string
	}{
		{
			name:        "the same base restamps with a new pull time",
			current:     true,
			wantRestamp: true,
		},
		{
			name:         "a new base rebuilds",
			wantRebuilds: 1,
			wantOut:      "   base image: new example.test/debian:12-slim\n",
		},
		{
			name:    "a failed pull is returned",
			pullErr: errors.New("registry unreachable"),
			wantErr: "registry unreachable",
		},
	} {
		t.Run("unchanged image with a due pull: "+tc.name, func(t *testing.T) {
			// Arrange
			var bases []string
			var restamped []docker.ImageInfo
			d := &dockertest.Fake{
				PullBaseFn: func(_, base string) (bool, error) {
					bases = append(bases, base)
					return tc.current, tc.pullErr
				},
				RestampImageFn: func(_ string, info docker.ImageInfo) error {
					restamped = append(restamped, info)
					return nil
				},
			}
			built := stubBuilds(d, nil)
			svc := newTestService(t, d, &fakeUpstream{})
			target := claudeTarget(toolimage.BuildOptions{
				Pull:     true,
				Registry: "example.test",
				Versions: map[string]string{layers.BaseName: "12-slim"},
			})
			info := &docker.ImageInfo{
				Version: "1.2.3",
				Pulled:  "2020-01-01T00:00:00Z",
			}

			// Act
			var err error
			out := iostreamstest.CaptureErr(t, func() { err = svc.rebuild(target, info, true) })

			// Assert
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, []string{"example.test/debian:12-slim"}, bases)
			assert.Equal(t, tc.wantOut, out)
			assert.Len(t, built.opts, tc.wantRebuilds)
			assert.Equal(t, tc.wantRestamp, len(restamped) == 1)
			if tc.wantRestamp {
				assert.True(t, docker.IsFresh(restamped[0].Pulled, time.Hour))
			}
		})
	}

	t.Run("no-cache rebuilds an unchanged image without checking its base", func(t *testing.T) {
		// Arrange
		pulled := false
		d := &dockertest.Fake{
			PullBaseFn: func(string, string) (bool, error) {
				pulled = true
				return true, nil
			},
		}
		built := stubBuilds(d, nil)
		target := claudeTarget(toolimage.BuildOptions{
			NoCache: true,
			Pull:    true,
		})

		// Act
		err := newTestService(t, d, &fakeUpstream{}).rebuild(target, &docker.ImageInfo{Version: "1.2.3"}, true)

		// Assert
		require.NoError(t, err)
		assert.Len(t, built.opts, 1)
		assert.False(t, pulled)
	})
}

func Test_rebuildCacheBust(t *testing.T) {
	info := &docker.ImageInfo{CacheBust: "recorded"}

	for _, tc := range []struct {
		name        string
		opts        toolimage.BuildOptions
		sameInstall bool
		want        string
	}{
		{
			name:        "the same install keeps the recorded one",
			opts:        toolimage.BuildOptions{CacheBust: "shared"},
			sameInstall: true,
			want:        "recorded",
		},
		{
			name: "another install takes the shared one",
			opts: toolimage.BuildOptions{CacheBust: "shared"},
			want: "shared",
		},
		{
			name: "no-cache takes the shared one",
			opts: toolimage.BuildOptions{
				NoCache:   true,
				CacheBust: "shared",
			},
			sameInstall: true,
			want:        "shared",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got := rebuildCacheBust(tc.opts, info, tc.sameInstall)

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}

	t.Run("is new without a recorded or shared one", func(t *testing.T) {
		// Act
		got := rebuildCacheBust(toolimage.BuildOptions{}, nil, false)

		// Assert
		assert.NotEmpty(t, got)
	})
}

func Test_builtAsRequested(t *testing.T) {
	info := &docker.ImageInfo{
		CLIVersion:     buildinfo.Version,
		RequestedBases: "node,java",
		VersionPins:    "java@17",
		Apt:            "make,gcc",
	}

	for _, tc := range []struct {
		name   string
		change func(info *docker.ImageInfo, opts *toolimage.BuildOptions)
		want   bool
	}{
		{
			name:   "the same request",
			change: func(*docker.ImageInfo, *toolimage.BuildOptions) {},
			want:   true,
		},
		{
			name:   "another CLI version",
			change: func(info *docker.ImageInfo, _ *toolimage.BuildOptions) { info.CLIVersion = "0-old" },
		},
		{
			name:   "another base",
			change: func(_ *docker.ImageInfo, opts *toolimage.BuildOptions) { opts.BaseOverride = []string{"node"} },
		},
		{
			name: "another pin",
			change: func(_ *docker.ImageInfo, opts *toolimage.BuildOptions) {
				opts.Versions = map[string]string{"java": "21"}
			},
		},
		{
			name:   "no apt packages",
			change: func(_ *docker.ImageInfo, opts *toolimage.BuildOptions) { opts.AptPackages = nil },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			changed := *info
			opts := toolimage.BuildOptions{
				BaseOverride: []string{
					"node",
					"java",
				},
				Versions: map[string]string{"java": "17"},
				AptPackages: []string{
					"make",
					"gcc",
				},
			}
			tc.change(&changed, &opts)

			// Act
			got := builtAsRequested(&changed, opts)

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}

func Test_recoverOpts(t *testing.T) {
	// Arrange
	home := t.TempDir()
	hash := storeCustomInstalls(t, home, agenticrc.CustomInstall{Name: "helm", Run: []string{"echo helm"}})
	info := &docker.ImageInfo{
		Base:               "node@24,java@21",
		RequestedBases:     "java",
		VersionArgs:        "debian@13-slim,node@24,java@17",
		VersionPins:        "java@17,node@22",
		Apt:                "make",
		Aqua:               "example/tool@v1.0.0,example/other@v2.0.0",
		CustomInstalls:     "helm",
		CustomInstallsHash: hash,
	}

	// Act
	result := recoverOpts(home, info, toolimage.BuildOptions{
		Versions:    map[string]string{"node": "24"},
		AptPackages: []string{"cmake"},
	})

	// Assert
	assert.Equal(t, []string{"java"}, result.BaseOverride)
	assert.Equal(t, map[string]string{
		"java": "17",
		"node": "24",
	}, result.Versions, "replays only the pins, a flag or config pin winning; debian takes the current default")
	assert.Equal(t, []string{"make", "cmake"}, result.AptPackages)
	assert.Equal(t, []string{"example/tool@v1.0.0", "example/other@v2.0.0"}, result.AquaPackages)
	assert.Equal(t, []agenticrc.CustomInstall{{Name: "helm", Run: []string{"echo helm"}}}, result.CustomInstalls)
}

func Test_recoverCustomInstalls(t *testing.T) {
	configHelm := agenticrc.CustomInstall{Name: "helm", Run: []string{"echo config"}}

	t.Run("stored installs win over config", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		hash := storeCustomInstalls(t, home, agenticrc.CustomInstall{Name: "helm", Run: []string{"echo helm"}})

		// Act
		installs := recoverCustomInstalls(home, &docker.ImageInfo{
			CustomInstalls:     "helm",
			CustomInstallsHash: hash,
		}, []agenticrc.CustomInstall{
			configHelm,
		})

		// Assert
		assert.Equal(t, []agenticrc.CustomInstall{{Name: "helm", Run: []string{"echo helm"}}}, installs)
	})

	t.Run("image without custom installs ignores config", func(t *testing.T) {
		// Act
		installs := recoverCustomInstalls(t.TempDir(), &docker.ImageInfo{}, []agenticrc.CustomInstall{configHelm})

		// Assert
		assert.Empty(t, installs)
	})

	t.Run("unstored installs are looked up by name in config", func(t *testing.T) {
		// Arrange
		info := &docker.ImageInfo{
			Image:              "agentic-claude",
			CustomInstalls:     "helm",
			CustomInstallsHash: agentichome.CustomInstallsHash([]agenticrc.CustomInstall{configHelm}),
		}

		// Act
		installs := recoverCustomInstalls(t.TempDir(), info, []agenticrc.CustomInstall{{Name: "kubectl"}, configHelm})

		// Assert
		assert.Equal(t, []agenticrc.CustomInstall{configHelm}, installs)
	})

	t.Run("names missing from config are dropped with a warning", func(t *testing.T) {
		// Arrange
		errLog := iostreamstest.StubErr(t)
		info := &docker.ImageInfo{Image: "agentic-claude", CustomInstalls: "helm,terraform"}

		// Act
		installs := recoverCustomInstalls(t.TempDir(), info, []agenticrc.CustomInstall{configHelm})

		// Assert
		assert.Equal(t, []agenticrc.CustomInstall{configHelm}, installs)
		assert.Contains(t, errLog.String(), "agentic-claude: custom installs terraform not found")
	})
}

func Test_applyPullThrottle(t *testing.T) {
	fresh := &docker.ImageInfo{Pulled: time.Now().UTC().Format(time.RFC3339)}
	stale := &docker.ImageInfo{Pulled: time.Now().Add(-25 * time.Hour).UTC().Format(time.RFC3339)}

	for _, tc := range []struct {
		name     string
		info     *docker.ImageInfo
		explicit bool
		wantPull bool
	}{
		{name: "explicit pull is kept even after a recent pull", info: fresh, explicit: true, wantPull: true},
		{name: "automatic pull is kept without an image", wantPull: true},
		{name: "automatic pull is kept after a stale pull", info: stale, wantPull: true},
		{name: "automatic pull is dropped after a recent pull", info: fresh},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := applyPullThrottle(toolimage.BuildOptions{Pull: true}, tc.info, tc.explicit)

			// Assert
			assert.Equal(t, tc.wantPull, result.Pull)
		})
	}
}

func Test_reportVersionChange(t *testing.T) {
	for _, tc := range []struct {
		name   string
		before string
		after  string
		want   string
	}{
		{name: "changed version", before: "1.0.0", after: "2.0.0", want: "   version: 1.0.0 -> 2.0.0\n"},
		{name: "same version", before: "1.0.0", after: "1.0.0", want: "   version: 1.0.0 (up to date)\n"},
		{name: "no before version", after: "1.0.0", want: "   version: 1.0.0\n"},
		{name: "no after version", before: "1.0.0", want: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			out := iostreamstest.CaptureErr(t, func() { reportVersionChange(tc.before, tc.after) })

			// Assert
			assert.Equal(t, tc.want, out)
		})
	}
}

func Test_mergeVersions(t *testing.T) {
	for _, tc := range []struct {
		name      string
		recovered map[string]string
		overrides map[string]string
		want      map[string]string
	}{
		{
			name:      "overrides win over recovered",
			recovered: map[string]string{"node": "24", "java": "17"},
			overrides: map[string]string{"java": "21"},
			want:      map[string]string{"node": "24", "java": "21"},
		},
		{
			name:      "empty override values are ignored",
			recovered: map[string]string{"node": "24"},
			overrides: map[string]string{"node": "", "java": "17"},
			want:      map[string]string{"node": "24", "java": "17"},
		},
		{
			name:      "no recovered values returns overrides",
			overrides: map[string]string{"java": "17"},
			want:      map[string]string{"java": "17"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := mergeVersions(tc.recovered, tc.overrides)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func Test_hasNewAptPackages(t *testing.T) {
	for _, tc := range []struct {
		name      string
		requested []string
		want      bool
	}{
		{name: "all packages in existing returns false", requested: []string{"make", "gcc"}},
		{name: "new package returns true", requested: []string{"make", "curl"}, want: true},
		{name: "empty requested returns false"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := hasNewAptPackages(tc.requested, []string{"make", "gcc", "jq"})

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func Test_layerChanges(t *testing.T) {
	set := layers.Builtin()
	debian := versions.Defaults().Debian
	current := docker.VersionArgsLabel(set, layers.BuildLayers(nil), nil)

	for _, tc := range []struct {
		name string
		info *docker.ImageInfo
		opts toolimage.BuildOptions
		want []string
	}{
		{
			name: "nothing for an unbuilt image",
		},
		{
			name: "nothing when the versions match",
			info: &docker.ImageInfo{VersionArgs: current},
		},
		{
			name: "a layer whose default changed",
			info: &docker.ImageInfo{VersionArgs: layers.BaseName + "@0-old"},
			want: []string{layers.BaseName + ": 0-old -> " + debian},
		},
		{
			name: "a layer the image lacked",
			info: &docker.ImageInfo{VersionArgs: current},
			opts: toolimage.BuildOptions{
				BaseOverride: []string{"java"},
				Versions:     map[string]string{"java": "17"},
			},
			want: []string{"java: 17"},
		},
		{
			name: "a layer no longer asked for",
			info: &docker.ImageInfo{VersionArgs: current + ",node@24,java@17"},
			opts: toolimage.BuildOptions{BaseOverride: []string{"java"}, Versions: map[string]string{"java": "17"}},
			want: []string{"node: 24 -> removed"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := layerChanges(set, tc.info, tc.opts)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}
