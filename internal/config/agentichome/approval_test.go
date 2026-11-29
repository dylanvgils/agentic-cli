package agentichome

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCheckSettings(t *testing.T) {
	buildLayer := func(dir string) agenticrc.Layer {
		rc := &agenticrc.Config{}
		rc.Build.AptPackages = []string{"jq"}
		rc.Run.Mounts = []string{"~/.example:/x:rw"}
		return agenticrc.Layer{Path: filepath.Join(dir, ".agenticrc.toml"), Config: rc}
	}
	// asked records the changed keys approve was shown
	asked := func(keys *[][]string) ApproveFunc {
		return func(_ agenticrc.Layer, changed []agenticrc.GuardedSetting) error {
			var names []string
			for _, s := range changed {
				names = append(names, s.Key)
			}
			*keys = append(*keys, names)
			return nil
		}
	}

	for _, tc := range []struct {
		name  string
		phase agenticrc.Phase
		other agenticrc.Phase
		want  [][]string
	}{
		{
			name:  "build asks each file for its build settings only",
			phase: agenticrc.PhaseBuild,
			other: agenticrc.PhaseRun,
			want:  [][]string{{"build.apt_packages"}, {"build.apt_packages"}},
		},
		{
			name:  "run asks each file for its run settings only",
			phase: agenticrc.PhaseRun,
			other: agenticrc.PhaseBuild,
			want:  [][]string{{"run.mounts"}, {"run.mounts"}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			toolHome := t.TempDir()
			parent := t.TempDir()
			layers := []agenticrc.Layer{buildLayer(parent), buildLayer(filepath.Join(parent, "project"))}
			var keys [][]string

			// Act
			err := CheckSettings(layers, toolHome, tc.phase, asked(&keys))

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, keys)
			state, err := LoadState(toolHome)
			require.NoError(t, err)
			for _, layer := range layers {
				approved := state.ApprovedSettingsOf(layer.Path)
				assert.Empty(t, layer.ChangedSettings(approved, tc.phase))
				assert.NotEmpty(t, layer.ChangedSettings(approved, tc.other))
			}
		})
	}

	t.Run("refused approval returns its error and saves nothing", func(t *testing.T) {
		// Arrange
		toolHome := t.TempDir()
		layer := buildLayer(t.TempDir())
		refuse := func(agenticrc.Layer, []agenticrc.GuardedSetting) error { return errors.New("settings not approved") }

		// Act
		err := CheckSettings([]agenticrc.Layer{layer}, toolHome, agenticrc.PhaseBuild, refuse)

		// Assert
		require.EqualError(t, err, "settings not approved")
		state, err := LoadState(toolHome)
		require.NoError(t, err)
		assert.Nil(t, state.ApprovedSettingsOf(layer.Path))
	})
}
