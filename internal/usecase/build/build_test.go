package build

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
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestService_Resolve(t *testing.T) {
	t.Run("names each tool's image in the approved config's namespace, with options from its flags and config", func(t *testing.T) {
		// Arrange
		rc := &agenticrc.Config{Namespace: "example"}
		flags := toolimage.BuildFlags{NoCache: true}
		req := Request{
			Names:   []string{"claude", "copilot"},
			Flags:   flags,
			Project: agenticrc.Project{Config: rc},
		}

		// Act
		plan, err := New(&dockertest.Fake{}, &fakePreloader{}, builtinRegistry(), layers.Builtin(), t.TempDir()).Resolve(req, &agentichometest.Approver{})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, Plan{
			Targets: []Target{
				{Tool: builtinTool("claude"), Image: "example-claude"},
				{Tool: builtinTool("copilot"), Image: "example-copilot"},
			},
			Opts: toolimage.BuildOptionsFor(flags, rc, layers.Builtin()),
		}, plan)
	})

	t.Run("adds the project's tools and keeps the definition of each target it defines", func(t *testing.T) {
		// Arrange
		defined := projectTool("testtool")
		req := Request{
			Names:   []string{"testtool", "claude"},
			Project: agenticrc.Project{Config: &agenticrc.Config{Tools: []agenticrc.Tool{defined}}},
		}
		svc := New(&dockertest.Fake{}, &fakePreloader{}, builtinRegistry(), layers.Builtin(), t.TempDir())

		// Act
		plan, err := svc.Resolve(req, &agentichometest.Approver{})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []Target{
			{Tool: tools.FromConfig(defined), Image: "agentic-testtool", Defined: &defined},
			{Tool: builtinTool("claude"), Image: "agentic-claude"},
		}, plan.Targets)
	})

	t.Run("a tool the project doesn't define rebuilds from what its image records", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		recorded := projectTool("testtool")
		registry := builtinRegistry()
		require.NoError(t, agentichome.SaveCustomTool(home, recorded))
		require.NoError(t, registry.Know("testtool"))
		info := &docker.ImageInfo{DefinitionHash: agentichome.CustomToolHash(recorded)}
		d := &dockertest.Fake{InspectImageFn: dockertest.InspectReturns(info, nil)}
		svc := New(d, &fakePreloader{}, registry, layers.Builtin(), home)
		req := Request{
			Names:   []string{"testtool"},
			Project: agenticrc.Project{Config: &agenticrc.Config{}},
		}

		// Act
		plan, err := svc.Resolve(req, &agentichometest.Approver{})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []Target{{Tool: tools.FromConfig(recorded), Image: "agentic-testtool"}}, plan.Targets)
	})

	for _, tc := range []struct {
		name    string
		all     bool
		wantErr string
	}{
		{
			name:    "fails the build of that tool",
			wantErr: "no stored definition of testtool",
		},
		{
			name: "is skipped by a build of all tools",
			all:  true,
		},
	} {
		t.Run("a tool without a definition "+tc.name, func(t *testing.T) {
			// Arrange
			logs := iostreamstest.StubErr(t)
			registry := builtinRegistry()
			require.NoError(t, registry.Know("testtool"))
			svc := New(&dockertest.Fake{}, &fakePreloader{}, registry, layers.Builtin(), t.TempDir())
			req := Request{
				Names:   []string{"claude", "testtool"},
				All:     tc.all,
				Project: agenticrc.Project{Config: &agenticrc.Config{}},
			}

			// Act
			plan, err := svc.Resolve(req, &agentichometest.Approver{})

			// Assert
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, []Target{{Tool: builtinTool("claude"), Image: "agentic-claude"}}, plan.Targets)
			assert.Contains(t, logs.String(), "warning: skipping testtool: no stored definition")
		})
	}

	t.Run("a build of all tools fails when every tool is skipped", func(t *testing.T) {
		// Arrange
		iostreamstest.StubErr(t)
		registry := builtinRegistry()
		require.NoError(t, registry.Know("testtool"))
		svc := New(&dockertest.Fake{}, &fakePreloader{}, registry, layers.Builtin(), t.TempDir())
		req := Request{
			Names:   []string{"testtool"},
			All:     true,
			Project: agenticrc.Project{Config: &agenticrc.Config{}},
		}

		// Act
		_, err := svc.Resolve(req, &agentichometest.Approver{})

		// Assert
		require.EqualError(t, err, "no tool to build")
	})

	t.Run("any other error fails a build of all tools", func(t *testing.T) {
		// Arrange
		req := Request{
			Names:         []string{"claude"},
			All:           true,
			NamespaceFlag: "Invalid!",
			Project:       agenticrc.Project{Config: &agenticrc.Config{}},
		}
		svc := New(&dockertest.Fake{}, &fakePreloader{}, builtinRegistry(), layers.Builtin(), t.TempDir())

		// Act
		_, err := svc.Resolve(req, &agentichometest.Approver{})

		// Assert
		require.ErrorContains(t, err, `invalid namespace "Invalid!"`)
	})

	for _, tc := range []struct {
		name    string
		names   []string
		all     bool
		wantErr string
	}{
		{
			name:    "is refused before the approval prompt when built",
			names:   []string{"claude"},
			wantErr: `tool "claude" is built in and can't be redefined`,
		},
		{
			name:  "is ignored when another tool is built",
			names: []string{"copilot"},
		},
		{
			name:  "is ignored by a build of all tools",
			names: []string{"claude", "copilot"},
			all:   true,
		},
	} {
		t.Run("a project tool under a built-in name "+tc.name, func(t *testing.T) {
			// Arrange
			logs := iostreamstest.StubErr(t)
			redefined := projectTool("claude")
			redefined.Build.Bases = []string{"ruby"}
			rc := &agenticrc.Config{Tools: []agenticrc.Tool{redefined}}
			req := Request{
				Names: tc.names,
				All:   tc.all,
				Project: agenticrc.Project{
					Layers: []agenticrc.Layer{{Path: "/example.test/.agenticrc.toml", Config: rc}},
					Config: rc,
				},
			}
			approver := &agentichometest.Approver{}
			if tc.wantErr != "" {
				approver = agentichometest.Refusing()
			}
			svc := New(&dockertest.Fake{}, &fakePreloader{}, builtinRegistry(), layers.Builtin(), t.TempDir())

			// Act
			plan, err := svc.Resolve(req, approver)

			// Assert
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			var want []Target
			for _, name := range tc.names {
				want = append(want, Target{Tool: builtinTool(name), Image: "agentic-" + name})
			}
			assert.Equal(t, want, plan.Targets)
			assert.Contains(t, logs.String(), `warning: project tools skipped: tool "claude" is built in and can't be redefined`)
		})
	}

	for _, tc := range []struct {
		name    string
		machine string
		project agenticrc.ToolList
		names   []string
		all     bool
		want    []string
		wantErr string
	}{
		{
			name:    "a tool the project disallows is refused",
			project: agenticrc.ToolList{"claude"},
			names:   []string{"copilot"},
			wantErr: "copilot is not allowed here",
		},
		{
			name:    "a tool agentic.json disallows is refused",
			machine: `{"allowed_tools": ["claude"]}`,
			names:   []string{"copilot"},
			wantErr: "copilot is not allowed on this machine",
		},
		{
			name:    "a build of all tools builds only the allowed ones",
			machine: `{"allowed_tools": ["claude", "copilot"]}`,
			project: agenticrc.ToolList{"claude", "pi"},
			names:   []string{"claude", "copilot", "pi"},
			all:     true,
			want:    []string{"agentic-claude"},
		},
		{
			name:    "a build of all tools without an allowed one fails",
			project: agenticrc.ToolList{"pi"},
			names:   []string{"claude", "copilot"},
			all:     true,
			wantErr: "allowed_tools allows no tool to build",
		},
		{
			name:    "a build of all tools fails on an unreadable agentic.json",
			machine: `{`,
			names:   []string{"claude"},
			all:     true,
			wantErr: "unexpected end of JSON input",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			home := t.TempDir()
			if tc.machine != "" {
				path := agentichome.ConfigFile(home)
				require.NoError(t, os.WriteFile(path, []byte(tc.machine), 0o600))
			}
			rc := &agenticrc.Config{Run: agenticrc.Run{AllowedTools: tc.project}}
			req := Request{
				Names: tc.names,
				All:   tc.all,
				Project: agenticrc.Project{
					Layers: []agenticrc.Layer{{Path: "/example.test/.agenticrc.toml", Config: rc}},
					Config: rc,
				},
			}
			approver := &agentichometest.Approver{}
			if tc.wantErr != "" {
				// A prompt would change the error
				approver = agentichometest.Refusing()
			}
			svc := New(&dockertest.Fake{}, &fakePreloader{}, builtinRegistry(), layers.Builtin(), home)

			// Act
			plan, err := svc.Resolve(req, approver)

			// Assert
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			var images []string
			for _, target := range plan.Targets {
				images = append(images, target.Image)
			}
			assert.Equal(t, tc.want, images)
		})
	}

	t.Run("an unknown base is refused before the approval prompt", func(t *testing.T) {
		// Arrange
		defined := projectTool("testtool")
		defined.Build.Bases = []string{"ruby"}
		rc := &agenticrc.Config{Tools: []agenticrc.Tool{defined}}
		req := Request{
			Names: []string{"testtool"},
			Project: agenticrc.Project{
				Layers: []agenticrc.Layer{{Path: "/example.test/.agenticrc.toml", Config: rc}},
				Config: rc,
			},
		}
		svc := New(&dockertest.Fake{}, &fakePreloader{}, builtinRegistry(), layers.Builtin(), t.TempDir())

		// Act
		_, err := svc.Resolve(req, agentichometest.Refusing())

		// Assert
		require.ErrorContains(t, err, `unknown base "ruby"`)
	})

	t.Run("unknown tool returns error", func(t *testing.T) {
		// Arrange
		req := Request{
			Names:   []string{"nonexistent"},
			Project: agenticrc.Project{Config: &agenticrc.Config{}},
		}

		// Act
		_, err := New(&dockertest.Fake{}, &fakePreloader{}, builtinRegistry(), layers.Builtin(), t.TempDir()).Resolve(req, &agentichometest.Approver{})

		// Assert
		assert.ErrorContains(t, err, "unknown tool")
	})

	t.Run("refused build settings stop the build", func(t *testing.T) {
		// Arrange
		layer := agentichometest.CustomInstallLayer(t)
		req := Request{
			Names:   []string{"claude"},
			Project: agenticrc.Project{Layers: []agenticrc.Layer{layer}, Config: layer.Config},
		}

		// Act
		_, err := New(&dockertest.Fake{}, &fakePreloader{}, builtinRegistry(), layers.Builtin(), t.TempDir()).Resolve(req, agentichometest.Refusing())

		// Assert
		require.EqualError(t, err, "settings not approved")
	})

	t.Run("a refused approval returns before any image or option is derived", func(t *testing.T) {
		// Arrange
		layer := agentichometest.CustomInstallLayer(t)
		req := Request{
			Names:   []string{"nonexistent"},
			Project: agenticrc.Project{Layers: []agenticrc.Layer{layer}, Config: layer.Config},
		}

		// Act
		_, err := New(&dockertest.Fake{}, &fakePreloader{}, builtinRegistry(), layers.Builtin(), t.TempDir()).Resolve(req, agentichometest.Refusing())

		// Assert
		require.EqualError(t, err, "settings not approved", "the unknown tool's image name is never derived")
	})
}

func TestService_DryRun(t *testing.T) {
	t.Run("prints the labelled dockerfile without building", func(t *testing.T) {
		// Arrange
		d := &dockertest.Fake{}
		built := stubBuilds(d, nil)
		errOut := iostreamstest.StubErr(t)
		out := iostreamstest.StubOut(t)

		// Act
		err := New(d, &fakePreloader{}, builtinRegistry(), layers.Builtin(), t.TempDir()).DryRun(newPlan(toolimage.BuildOptions{}, "claude"))

		// Assert
		require.NoError(t, err)
		assert.Empty(t, *built)
		assert.Contains(t, out.String(), "FROM")
		assert.NotContains(t, out.String(), "AS proxy", "the proxy image builds separately")
		assert.Equal(t, "agentic: claude Dockerfile:\n\n", errOut.String())
	})
}

func TestService_Apply(t *testing.T) {
	t.Run("builds each tool, then prunes and records the checks", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		pruned := false
		d := &dockertest.Fake{PruneImagesFn: func() (string, error) { pruned = true; return "", nil }}
		built := stubBuilds(d, nil)

		// Act
		var err error
		out := iostreamstest.CaptureErr(t, func() {
			err = New(d, &fakePreloader{}, builtinRegistry(), layers.Builtin(), home).Apply(newPlan(toolimage.BuildOptions{}, "claude", "copilot", "opencode"))
		})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"claude", "copilot", "opencode"}, *built)
		assert.Equal(t, "=> agentic-claude\n=> agentic-copilot\n=> agentic-opencode\n", out)
		assert.True(t, pruned)
		state, err := agentichome.LoadState(home)
		require.NoError(t, err)
		assert.Contains(t, state.LastToolVersionCheck, "claude")
		assert.Contains(t, state.LastToolVersionCheck, "opencode")
	})

	t.Run("builds every tool with the same new cache keys", func(t *testing.T) {
		// Arrange
		iostreamstest.StubErr(t)
		var got []toolimage.BuildOptions
		d := &dockertest.Fake{BuildToolFn: func(_ tools.Tool, _ string, opts toolimage.BuildOptions) error {
			got = append(got, opts)
			return nil
		}}
		svc := New(d, &fakePreloader{}, builtinRegistry(), layers.Builtin(), t.TempDir())

		// Act
		err := svc.Apply(newPlan(toolimage.BuildOptions{}, "claude", "copilot"))

		// Assert
		require.NoError(t, err)
		require.Len(t, got, 2)
		assert.NotEmpty(t, got[0].CacheBust)
		assert.NotEmpty(t, got[0].AptRefresh)
		assert.Equal(t, got[0], got[1])
	})

	t.Run("pulls the base image once and reuses an image's cache bust", func(t *testing.T) {
		// Arrange
		iostreamstest.StubErr(t)
		pulls := 0
		var got []string
		info := &docker.ImageInfo{
			VersionArgs:  docker.VersionArgsLabel(layers.Builtin(), layers.BuildLayers(nil), nil),
			CacheBust:    "recorded",
			AptRefreshed: docker.AptRefresh(7 * 24 * time.Hour),
		}
		d := &dockertest.Fake{
			PullImageFn:    func(string) error { pulls++; return nil },
			InspectImageFn: dockertest.InspectReturns(info, nil),
			BuildToolFn: func(_ tools.Tool, _ string, opts toolimage.BuildOptions) error {
				got = append(got, opts.CacheBust)
				return nil
			},
		}
		svc := New(d, &fakePreloader{}, builtinRegistry(), layers.Builtin(), t.TempDir())

		// Act
		err := svc.Apply(newPlan(toolimage.BuildOptions{}, "claude", "claude"))

		// Assert
		require.NoError(t, err)
		assert.Equal(t, 1, pulls)
		assert.Equal(t, []string{"recorded", "recorded"}, got)
	})

	t.Run("remembers a built project tool", func(t *testing.T) {
		// Arrange
		iostreamstest.StubErr(t)
		home := t.TempDir()
		defined := projectTool("testtool")
		plan := Plan{Targets: []Target{{Tool: tools.FromConfig(defined), Image: "agentic-testtool", Defined: &defined}}}
		svc := New(&dockertest.Fake{}, &fakePreloader{}, builtinRegistry(), layers.Builtin(), home)

		// Act
		err := svc.Apply(plan)

		// Assert
		require.NoError(t, err)
		stored, err := agentichome.LoadCustomTools(home)
		require.NoError(t, err)
		assert.Equal(t, []agenticrc.Tool{defined}, stored)
	})

	t.Run("stores custom installs again when a prune removed them during the build", func(t *testing.T) {
		// Arrange
		iostreamstest.StubErr(t)
		home := t.TempDir()
		installs := []agenticrc.CustomInstall{{Name: "helm", Run: []string{"echo helm"}}}
		hash := agentichome.CustomInstallsHash(installs)
		d := &dockertest.Fake{BuildToolFn: func(tools.Tool, string, toolimage.BuildOptions) error {
			return agentichome.RemoveCustomInstalls(home, hash)
		}}
		plan := newPlan(toolimage.BuildOptions{CustomInstalls: installs}, "claude")

		// Act
		err := New(d, &fakePreloader{}, builtinRegistry(), layers.Builtin(), home).Apply(plan)

		// Assert
		require.NoError(t, err)
		_, ok := agentichome.LoadCustomInstalls(home, hash)
		assert.True(t, ok)
	})

	t.Run("stores custom installs before building", func(t *testing.T) {
		// Arrange
		iostreamstest.StubErr(t)
		home := t.TempDir()
		installs := []agenticrc.CustomInstall{{Name: "helm", Run: []string{"echo helm"}}}

		// Act
		err := New(&dockertest.Fake{}, &fakePreloader{}, builtinRegistry(), layers.Builtin(), home).Apply(newPlan(toolimage.BuildOptions{CustomInstalls: installs}, "claude"))

		// Assert
		require.NoError(t, err)
		stored, ok := agentichome.LoadCustomInstalls(home, agentichome.CustomInstallsHash(installs))
		assert.True(t, ok)
		assert.Equal(t, installs, stored)
	})

	for _, tc := range []struct {
		name string
		opts toolimage.BuildOptions
		want string
	}{
		{name: "nothing but the image without overrides", want: "=> agentic-claude\n"},
		{
			name: "base and apt overrides",
			opts: toolimage.BuildOptions{
				BaseOverride: []string{"java", "dotnet"},
				AptPackages:  []string{"curl", "jq"},
			},
			want: "=> agentic-claude\n   base: java, dotnet\n   apt: curl, jq\n",
		},
	} {
		t.Run("reports "+tc.name, func(t *testing.T) {
			// Arrange
			svc := New(&dockertest.Fake{}, &fakePreloader{}, builtinRegistry(), layers.Builtin(), t.TempDir())
			plan := newPlan(tc.opts, "claude")

			// Act
			var err error
			out := iostreamstest.CaptureErr(t, func() { err = svc.Apply(plan) })

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, out)
		})
	}

	t.Run("a failed target is named in the error, and the others still build", func(t *testing.T) {
		// Arrange
		logs := iostreamstest.StubErr(t)
		home := t.TempDir()
		pruned := false
		d := &dockertest.Fake{
			PruneImagesFn: func() (string, error) { pruned = true; return "", nil },
			BuildToolFn: func(tool tools.Tool, _ string, _ toolimage.BuildOptions) error {
				if tool.Name == "copilot" {
					return errors.New("no space")
				}
				return nil
			},
		}
		plan := newPlan(toolimage.BuildOptions{}, "claude", "copilot", "opencode")
		preloader := &fakePreloader{}
		svc := New(d, preloader, builtinRegistry(), layers.Builtin(), home)

		// Act
		err := svc.Apply(plan)

		// Assert
		require.EqualError(t, err, "build failed for agentic-copilot")
		wantLogs := "=> agentic-claude\n=> agentic-copilot\nagentic: warning: agentic-copilot: no space\n=> agentic-opencode\n"
		assert.Equal(t, wantLogs, logs.String())
		assert.True(t, pruned)
		assert.Equal(t, []string{"agentic-claude", "agentic-opencode"}, preloader.images)
		state, err := agentichome.LoadState(home)
		require.NoError(t, err)
		recorded := slices.Sorted(maps.Keys(state.LastToolVersionCheck))
		assert.Equal(t, []string{"claude", "opencode"}, recorded)
	})

	t.Run("a lone failed target returns its own error", func(t *testing.T) {
		// Arrange
		iostreamstest.StubErr(t)
		errBuild := errors.New("no space")
		d := &dockertest.Fake{}
		stubBuilds(d, errBuild)
		plan := newPlan(toolimage.BuildOptions{}, "claude")
		svc := New(d, &fakePreloader{}, builtinRegistry(), layers.Builtin(), t.TempDir())

		// Act
		err := svc.Apply(plan)

		// Assert
		assert.Equal(t, errBuild, err)
	})

	t.Run("a failed prune does not fail the build", func(t *testing.T) {
		// Arrange
		iostreamstest.StubErr(t)
		d := &dockertest.Fake{PruneImagesFn: func() (string, error) { return "", errors.New("prune failed") }}

		// Act
		err := New(d, &fakePreloader{}, builtinRegistry(), layers.Builtin(), t.TempDir()).Apply(newPlan(toolimage.BuildOptions{}, "claude"))

		// Assert
		require.NoError(t, err)
	})
}

func Test_Service_pullBase(t *testing.T) {
	const base = "registry.example.test/debian:12-slim"

	for _, tc := range []struct {
		name     string
		opts     toolimage.BuildOptions
		err      error
		want     []string
		wantLogs string
	}{
		{
			name: "pulls the base image",
			want: []string{base},
		},
		{
			name:     "a failed pull only warns",
			err:      errors.New("unreachable"),
			want:     []string{base},
			wantLogs: "agentic: warning: could not check for a newer base image: unreachable\n",
		},
		{
			name: "leaves a requested pull to the build",
			opts: toolimage.BuildOptions{Pull: true},
		},
		{
			name: "leaves the pull of no-cache to the build",
			opts: toolimage.BuildOptions{NoCache: true},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			var pulled []string
			d := &dockertest.Fake{PullImageFn: func(image string) error {
				pulled = append(pulled, image)
				return tc.err
			}}
			svc := New(d, &fakePreloader{}, builtinRegistry(), layers.Builtin(), t.TempDir())
			opts := tc.opts
			opts.Registry = "registry.example.test"
			opts.Versions = map[string]string{layers.BaseName: "12-slim"}

			// Act
			logs := iostreamstest.CaptureErr(t, func() { svc.pullBase(opts) })

			// Assert
			assert.Equal(t, tc.want, pulled)
			assert.Equal(t, tc.wantLogs, logs)
		})
	}
}

func Test_Service_cacheBust(t *testing.T) {
	set := layers.Builtin()
	baseLayers := layers.BuildLayers(nil)
	built := &docker.ImageInfo{
		VersionArgs: docker.VersionArgsLabel(set, baseLayers, nil),
		CacheBust:   "recorded",
	}

	for _, tc := range []struct {
		name string
		info *docker.ImageInfo
		err  error
		opts toolimage.BuildOptions
		want string
	}{
		{
			name: "keeps the image's for the same inputs",
			info: built,
			want: "recorded",
		},
		{
			name: "is new for other inputs",
			info: built,
			opts: toolimage.BuildOptions{AptPackages: []string{"make"}},
			want: "new",
		},
		{
			name: "is new for other custom installs",
			info: built,
			opts: toolimage.BuildOptions{CustomInstalls: []agenticrc.CustomInstall{{Name: "helm"}}},
			want: "new",
		},
		{
			name: "is new with no-cache",
			info: built,
			opts: toolimage.BuildOptions{NoCache: true},
			want: "new",
		},
		{
			name: "is new with a skipped install checksum",
			info: built,
			opts: toolimage.BuildOptions{SkipInstallChecksum: true},
			want: "new",
		},
		{
			name: "is new without an image",
			want: "new",
		},
		{
			name: "is new when the image can't be inspected",
			err:  errors.New("inspect failed"),
			want: "new",
		},
		{
			name: "is empty for an imported cache",
			info: built,
			opts: toolimage.BuildOptions{CacheFrom: []string{"type=local,src=/a"}},
		},
		{
			name: "is empty for an exported cache, also with no-cache",
			opts: toolimage.BuildOptions{
				NoCache: true,
				CacheTo: []string{"type=local,dest=/a"},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			d := &dockertest.Fake{InspectImageFn: dockertest.InspectReturns(tc.info, tc.err)}
			svc := New(d, &fakePreloader{}, builtinRegistry(), set, t.TempDir())
			target := Target{Tool: tools.Tool{Name: "testtool"}}

			// Act
			got := svc.cacheBust(tc.opts, target, "new")

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}
