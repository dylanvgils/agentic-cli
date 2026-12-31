package run

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
)

func Test_runConfig_ephemeralDirs(t *testing.T) {
	tmp := tools.TmpDir()
	npmCache := tools.NpmCacheDir()
	node := &docker.ImageInfo{Base: "node@24.2.0"}

	for _, tc := range []struct {
		name     string
		toolDirs []sandbox.EphemeralDir
		image    *docker.ImageInfo
		mounts   []string
		want     []sandbox.EphemeralDir
	}{
		{
			name:     "image not built",
			toolDirs: []sandbox.EphemeralDir{tmp},
			want:     []sandbox.EphemeralDir{tmp},
		},
		{
			name:     "image without node",
			toolDirs: []sandbox.EphemeralDir{tmp},
			image:    &docker.ImageInfo{Base: "java@21"},
			want:     []sandbox.EphemeralDir{tmp},
		},
		{
			name:     "image with node adds the npm cache",
			toolDirs: []sandbox.EphemeralDir{tmp},
			image:    node,
			want:     []sandbox.EphemeralDir{tmp, npmCache},
		},
		{
			name:     "tool with an npm cache gets one",
			toolDirs: []sandbox.EphemeralDir{tmp, npmCache},
			image:    node,
			want:     []sandbox.EphemeralDir{tmp, npmCache},
		},
		{
			name:     "mount replaces the npm cache",
			toolDirs: []sandbox.EphemeralDir{tmp},
			image:    node,
			mounts:   []string{"npm:$CONTAINER_HOME/.npm/"},
			want:     []sandbox.EphemeralDir{tmp},
		},
		{
			name:     "mount over the home holds the npm cache",
			toolDirs: []sandbox.EphemeralDir{tmp},
			image:    node,
			mounts:   []string{"home:$CONTAINER_HOME"},
			want:     []sandbox.EphemeralDir{tmp},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			c := newTestRunConfig(t)
			c.Tool.Runtime.EphemeralDirs = tc.toolDirs
			c.Image = tc.image
			c.Mounts.Base = parseMounts(t, "", tc.mounts...)

			// Act
			dirs := c.ephemeralDirs()

			// Assert
			assert.Equal(t, tc.want, dirs)
		})
	}
}
