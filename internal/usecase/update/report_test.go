package update

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/image/versions"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/stretchr/testify/assert"
)

func Test_reportAptRefresh(t *testing.T) {
	for _, tc := range []struct {
		name string
		info *docker.ImageInfo
		want string
	}{
		{name: "nothing for an unbuilt image"},
		{
			name: "nothing when the day stays",
			info: &docker.ImageInfo{AptRefreshed: "2026-08-21T00:00:00Z"},
		},
		{
			name: "a refresh when the day changes",
			info: &docker.ImageInfo{AptRefreshed: "2026-08-01T00:00:00Z"},
			want: "   apt packages: refresh\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			out := iostreamstest.CaptureErr(t, func() { reportAptRefresh(tc.info, "2026-08-21T00:00:00Z") })

			// Assert
			assert.Equal(t, tc.want, out)
		})
	}
}

func Test_reportSkippedChecksum(t *testing.T) {
	skipped := &docker.ImageInfo{ChecksumSkipped: "true"}

	for _, tc := range []struct {
		name string
		info *docker.ImageInfo
		opts toolimage.BuildOptions
		want string
	}{
		{name: "nothing for an unbuilt image"},
		{
			name: "nothing for a verified image",
			info: &docker.ImageInfo{},
		},
		{
			name: "nothing when skipping it again",
			info: skipped,
			opts: toolimage.BuildOptions{SkipInstallChecksum: true},
		},
		{
			name: "a check for an image that skipped it",
			info: skipped,
			want: "   install checksum: was skipped, check again\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			out := iostreamstest.CaptureErr(t, func() { reportSkippedChecksum(tc.info, tc.opts) })

			// Assert
			assert.Equal(t, tc.want, out)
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

func Test_layerChanges(t *testing.T) {
	set := layers.Builtin()
	debian := versions.Defaults().Debian
	current := docker.VersionArgsLabel(set, layers.BuildLayers(nil), nil)

	for _, tc := range []struct {
		name string
		info *docker.ImageInfo
		tool tools.Tool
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
			name: "a layer the tool requires",
			info: &docker.ImageInfo{VersionArgs: current},
			tool: tools.Tool{Build: tools.Build{Extras: []string{"java"}}},
			opts: toolimage.BuildOptions{Versions: map[string]string{"java": "17"}},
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
			// Arrange
			target := Target{
				Tool: tc.tool,
				Opts: tc.opts,
			}

			// Act
			result := layerChanges(set, tc.info, target)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}
