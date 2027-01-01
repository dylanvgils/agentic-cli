package cli

import (
	"testing"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_runUpdate(t *testing.T) {
	// Keep the repo's own .agenticrc.toml out of the test
	t.Chdir(t.TempDir())

	stubUpstream(t, "")

	built := &docker.ImageInfo{Version: "1.0.0"}
	recentlyPulled := &docker.ImageInfo{Version: "1.0.0", Pulled: time.Now().UTC().Format(time.RFC3339)}

	for _, tc := range []struct {
		name  string
		info  *docker.ImageInfo
		flags map[string]string
		want  func(toolimage.BuildOptions) bool
	}{
		{name: "pull flag defaults true", info: built, want: func(o toolimage.BuildOptions) bool { return o.Pull }},
		{
			name:  "pull flag can be disabled",
			info:  built,
			flags: map[string]string{"pull": "false"},
			want:  func(o toolimage.BuildOptions) bool { return !o.Pull },
		},
		{
			name:  "explicit pull is kept after a recent pull",
			info:  recentlyPulled,
			flags: map[string]string{"pull": "true"},
			want:  func(o toolimage.BuildOptions) bool { return o.Pull },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			opts := stubBuildTool(t, tc.info)
			for name, value := range tc.flags {
				stubFlag(t, updateCmd, name, value)
			}

			// Act
			err := runUpdate(updateCmd, []string{"claude"})

			// Assert
			require.NoError(t, err)
			assert.True(t, tc.want(*opts))
		})
	}

	t.Run("dry run flag prints dockerfile and skips update", func(t *testing.T) {
		// Arrange
		var updateCalled bool
		stubDocker(t, &dockertest.Fake{
			BuildToolFn: func(_ tools.Tool, _ string, _ toolimage.BuildOptions) error {
				updateCalled = true
				return nil
			},
		})

		stubFlag(t, updateCmd, "dry-run", "true")

		// Act
		out := iostreamstest.CaptureOut(t, func() {
			err := runUpdate(updateCmd, []string{"claude"})
			require.NoError(t, err)
		})

		// Assert
		assert.False(t, updateCalled)
		assert.Contains(t, out, "FROM")
	})

	t.Run("changed build setting says update may apply only some", func(t *testing.T) {
		// Arrange
		withTempToolHome(t)
		dir := t.TempDir()
		t.Chdir(dir)
		writeRC(t, dir, "[build]\napt_packages = [\"example\"]\n")
		stubBuildTool(t, built)
		iostreamstest.StubTerminal(t, "y\n")
		logs := iostreamstest.StubErr(t)

		// Act
		err := runUpdate(updateCmd, []string{"claude"})

		// Assert
		require.NoError(t, err)
		assert.Contains(t, logs.String(), "update may apply only some of the [build] settings")
	})

	t.Run("all without images prints message", func(t *testing.T) {
		// Arrange
		stubDocker(t, &dockertest.Fake{})
		stubFlag(t, updateCmd, allFlagName, "true")
		logBuf := iostreamstest.StubErr(t)

		// Act
		err := runUpdate(updateCmd, []string{})

		// Assert
		require.NoError(t, err)
		assert.Contains(t, logBuf.String(), "agentic: no agentic images found")
	})

	t.Run("all with only skipped images doesn't say there are none", func(t *testing.T) {
		// Arrange
		stubDocker(t, &dockertest.Fake{ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
			return []*docker.ImageInfo{{Image: "agentic-testtool", Namespace: "agentic", Tool: "testtool"}}, nil
		}})
		stubFlag(t, updateCmd, allFlagName, "true")
		logBuf := iostreamstest.StubErr(t)

		// Act
		err := runUpdate(updateCmd, []string{})

		// Assert
		require.NoError(t, err)
		assert.Contains(t, logBuf.String(), "skipping agentic-testtool")
		assert.NotContains(t, logBuf.String(), "no agentic images found")
	})

	t.Run("all flag updates all images", func(t *testing.T) {
		// Arrange
		logBuf := iostreamstest.StubErr(t)
		var updated []string
		stubDocker(t, &dockertest.Fake{
			BuildToolFn: func(tool tools.Tool, _ string, _ toolimage.BuildOptions) error {
				updated = append(updated, tool.Name)
				return nil
			},
			InspectImageFn: dockertest.InspectReturns(&docker.ImageInfo{Version: "1.0.0"}, nil),
			ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
				return []*docker.ImageInfo{
					{Image: "agentic-claude", Namespace: "agentic", Tool: "claude", Base: "node@24"},
					{Image: "work-copilot", Namespace: "work", Tool: "copilot", Base: "node@24"},
				}, nil
			},
		})

		cmd := updateCmd
		stubFlag(t, cmd, allFlagName, "true")

		// Act
		err := runUpdate(cmd, []string{})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"claude", "copilot"}, updated)
		assert.Contains(t, logBuf.String(), "agentic: updating 2 image(s): agentic-claude, work-copilot")
	})

	for _, tc := range []struct {
		name string
		rc   string
		info *docker.ImageInfo
		flag string
		want func(toolimage.BuildOptions) bool
	}{
		{
			name: "base-exact overrides rc bases and per-image label recovery",
			rc:   "[build]\nbases = [\"java\"]\n",
			info: &docker.ImageInfo{Version: "1.0.0", Base: "go@1.23"},
			flag: "base-exact",
			want: func(o toolimage.BuildOptions) bool { return len(o.BaseOverride) == 0 && o.BaseExact },
		},
		{
			name: "apt-exact overrides rc apt and per-image label recovery",
			rc:   "[build]\napt_packages = [\"make\"]\n",
			info: &docker.ImageInfo{Version: "1.0.0", Apt: "cmake"},
			flag: "apt-exact",
			want: func(o toolimage.BuildOptions) bool { return len(o.AptPackages) == 0 && o.AptExact },
		},
	} {
		t.Run(tc.name+", even when empty", func(t *testing.T) {
			// Arrange - neither the rc's value nor the image's recovered one may survive
			withTempToolHome(t)
			dir := t.TempDir()
			writeApprovedRC(t, dir, tc.rc)
			t.Chdir(dir)
			opts := stubBuildTool(t, tc.info)
			stubFlag(t, updateCmd, tc.flag, "")

			// Act
			err := runUpdate(updateCmd, []string{"claude"})

			// Assert
			require.NoError(t, err)
			assert.True(t, tc.want(*opts))
		})
	}
}

// Test_buildFlagsSet checks which flags count; TestUpdateOptionsFor covers their effect.
func Test_buildFlagsSet(t *testing.T) {
	for _, tc := range []struct {
		name        string
		flags       map[string]string
		wantBaseSet bool
		wantAptSet  bool
	}{
		{name: "no flags sets neither"},
		{name: "each flag pair counts on its own", flags: map[string]string{"apt-exact": "curl"}, wantAptSet: true},
		{name: "--base counts for bases", flags: map[string]string{"base": "java"}, wantBaseSet: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			cmd := &cobra.Command{Use: "test"}
			addBuildFlags(cmd)
			for name, value := range tc.flags {
				require.NoError(t, cmd.Flags().Set(name, value))
			}

			// Act
			baseSet, aptSet := buildFlagsSet(cmd)

			// Assert
			assert.Equal(t, tc.wantBaseSet, baseSet)
			assert.Equal(t, tc.wantAptSet, aptSet)
		})
	}
}
