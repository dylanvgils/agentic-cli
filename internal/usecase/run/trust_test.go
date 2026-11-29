package run

import (
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_checkSettings(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*agenticrc.Config)
		want  [][]string
	}{
		{
			name:  "changed run settings are asked",
			setup: func(rc *agenticrc.Config) { rc.Run.Mounts = []string{"~/.example:/x:rw"} },
			want:  [][]string{{"run.mounts"}},
		},
		{
			name:  "build settings are left to the build",
			setup: func(rc *agenticrc.Config) { rc.Build.AquaPackages = []string{"example/tool@v1.0.0"} },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			rc := &agenticrc.Config{}
			tc.setup(rc)
			layer := agenticrc.Layer{Path: filepath.Join(t.TempDir(), ".agenticrc.toml"), Config: rc}
			p := &fakePrompter{}

			// Act
			approved, err := checkSettings(agenticrc.Project{Layers: []agenticrc.Layer{layer}, Config: rc}, t.TempDir(), p)

			// Assert
			require.NoError(t, err)
			assert.Same(t, rc, approved.Config(), "the run reads the approved project's config")
			assert.Equal(t, []agenticrc.Layer{layer}, approved.Layers())
			assert.Equal(t, tc.want, p.settingsAsked)
		})
	}
}
