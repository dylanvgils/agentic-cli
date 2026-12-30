package update

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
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

func Test_Service_resolveTool(t *testing.T) {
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

func Test_Service_resolveAll(t *testing.T) {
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
		svc := New(d, &fakeUpstream{}, builtinRegistry(), layers.Builtin(), home)

		// Act
		plan, err := svc.resolveAll("", opts, true)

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

func Test_Service_listImages(t *testing.T) {
	for _, tc := range []struct {
		name        string
		tool        string
		wantFilters []docker.ImageFilter
	}{
		{name: "lists every image without a tool"},
		{
			name:        "filters on the tool",
			tool:        "claude",
			wantFilters: []docker.ImageFilter{docker.ToolFilter("claude")},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			var got []docker.ImageFilter
			d := &dockertest.Fake{ListAllImagesFn: func(filters ...docker.ImageFilter) ([]*docker.ImageInfo, error) {
				got = filters
				return nil, nil
			}}
			svc := newTestService(t, d, &fakeUpstream{})

			// Act
			_, err := svc.listImages(tc.tool)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.wantFilters, got)
		})
	}
}

func Test_Service_applyPullThrottle(t *testing.T) {
	recent := time.Now().Add(-time.Hour)
	old := time.Now().Add(-25 * time.Hour)
	imagePulled := func(at time.Time) *docker.ImageInfo {
		return &docker.ImageInfo{
			Image:  "agentic-claude",
			Pulled: at.UTC().Format(time.RFC3339),
		}
	}

	for _, tc := range []struct {
		name     string
		info     *docker.ImageInfo
		checked  time.Time
		explicit bool
		wantPull bool
	}{
		{
			name:     "explicit pull is kept even after a recent pull and check",
			info:     imagePulled(recent),
			checked:  recent,
			explicit: true,
			wantPull: true,
		},
		{
			name:     "automatic pull is kept without an image",
			wantPull: true,
		},
		{
			name:     "automatic pull is kept after an old pull without a check",
			info:     imagePulled(old),
			wantPull: true,
		},
		{
			name: "automatic pull is dropped after a recent pull",
			info: imagePulled(recent),
		},
		{
			name:    "automatic pull is dropped after a recent check",
			info:    imagePulled(old),
			checked: recent,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			svc := newTestService(t, &dockertest.Fake{}, &fakeUpstream{})
			state := &agentichome.State{}
			require.NoError(t, state.MarkBaseChecked("agentic-claude", tc.checked, svc.home))

			// Act
			result := svc.applyPullThrottle(toolimage.BuildOptions{Pull: true}, tc.info, tc.explicit)

			// Assert
			assert.Equal(t, tc.wantPull, result.Pull)
		})
	}
}

func Test_Service_baseCheckedRecently(t *testing.T) {
	for _, tc := range []struct {
		name  string
		state string
		want  bool
	}{
		{
			name:  "true within the interval",
			state: baseCheckState(t, time.Now().Add(-23*time.Hour)),
			want:  true,
		},
		{
			name:  "false after the interval",
			state: baseCheckState(t, time.Now().Add(-25*time.Hour)),
		},
		{
			name:  "false for an unchecked image",
			state: "{}",
		},
		{
			name:  "false when the state can't be read",
			state: "{",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			svc := newTestService(t, &dockertest.Fake{}, &fakeUpstream{})
			path := agentichome.StateFile(svc.home)
			require.NoError(t, os.WriteFile(path, []byte(tc.state), 0o600))

			// Act
			got := svc.baseCheckedRecently("agentic-claude")

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}

// baseCheckState returns a state.json that records agentic-claude as checked at.
func baseCheckState(t *testing.T, at time.Time) string {
	t.Helper()
	state := agentichome.State{LastBaseCheck: map[string]time.Time{"agentic-claude": at}}
	content, err := json.Marshal(state)
	require.NoError(t, err)
	return string(content)
}
