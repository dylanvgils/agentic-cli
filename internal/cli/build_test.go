package cli

import (
	"slices"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/tool"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_runBuild(t *testing.T) {
	// Keep the repo's own .agenticrc.toml out of the test
	t.Chdir(t.TempDir())

	for _, tc := range []struct {
		flag  string
		value string
		want  func(tools.BuildOptions) bool
	}{
		{flag: "no-cache", value: "true", want: func(o tools.BuildOptions) bool { return o.NoCache }},
		{
			flag:  "skip-install-checksum",
			value: "true",
			want:  func(o tools.BuildOptions) bool { return o.SkipInstallChecksum },
		},
		{flag: "pull", value: "true", want: func(o tools.BuildOptions) bool { return o.Pull }},
		{flag: "cache-from", value: "type=local,src=/cache", want: func(o tools.BuildOptions) bool {
			return slices.Equal(o.CacheFrom, []string{"type=local,src=/cache"})
		}},
		{flag: "cache-to", value: "type=local,dest=/cache", want: func(o tools.BuildOptions) bool {
			return slices.Equal(o.CacheTo, []string{"type=local,dest=/cache"})
		}},
		{flag: "node", value: "22", want: func(o tools.BuildOptions) bool { return o.Versions["node"] == "22" }},
	} {
		t.Run(tc.flag+" flag sets opt", func(t *testing.T) {
			// Arrange
			opts := stubBuildTool(t, nil)
			stubFlag(t, buildCmd, tc.flag, tc.value)

			// Act
			err := runBuild(buildCmd, []string{"claude"})

			// Assert
			require.NoError(t, err)
			assert.True(t, tc.want(*opts))
		})
	}

	t.Run("all flag builds every tool", func(t *testing.T) {
		// Arrange
		var built []string
		stubDocker(t, &dockertest.Fake{BuildToolFn: func(t tool.Tool, _ string, _ tools.BuildOptions) error {
			built = append(built, t.Name)
			return nil
		}})

		stubFlag(t, buildCmd, allFlagName, "true")

		// Act
		err := runBuild(buildCmd, nil)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, toolRegistry.Names(), built)
	})

	t.Run("dry run flag prints dockerfile and skips build", func(t *testing.T) {
		// Arrange
		var buildCalled bool
		stubDocker(t, &dockertest.Fake{BuildToolFn: func(_ tool.Tool, _ string, _ tools.BuildOptions) error {
			buildCalled = true
			return nil
		}})

		stubFlag(t, buildCmd, "dry-run", "true")

		// Act
		out := iostreamstest.CaptureOut(t, func() {
			err := runBuild(buildCmd, []string{"claude"})
			require.NoError(t, err)
		})

		// Assert
		assert.False(t, buildCalled)
		assert.Contains(t, out, "FROM")
	})
}
