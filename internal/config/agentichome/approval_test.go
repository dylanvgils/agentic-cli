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

	t.Run("asks for and saves only the phase's changed settings", func(t *testing.T) {
		// Arrange
		toolHome := t.TempDir()
		layer := buildLayer(t.TempDir())
		var keys [][]string

		// Act
		err := CheckSettings([]agenticrc.Layer{layer}, toolHome, agenticrc.PhaseBuild, asked(&keys))

		// Assert
		require.NoError(t, err)
		assert.Equal(t, [][]string{{"build.apt_packages"}}, keys)
		state, err := LoadState(toolHome)
		require.NoError(t, err)
		approved := state.ApprovedHashes(layer.Path)
		assert.Empty(t, layer.ChangedSettings(approved, agenticrc.PhaseBuild))
		assert.NotEmpty(t, layer.ChangedSettings(approved, agenticrc.PhaseRun))
	})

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
		assert.Nil(t, state.ApprovedHashes(layer.Path))
	})

	t.Run("every config file is asked about", func(t *testing.T) {
		// Arrange
		parent := t.TempDir()
		layers := []agenticrc.Layer{buildLayer(parent), buildLayer(filepath.Join(parent, "project"))}
		var keys [][]string

		// Act
		err := CheckSettings(layers, t.TempDir(), agenticrc.PhaseRun, asked(&keys))

		// Assert
		require.NoError(t, err)
		assert.Equal(t, [][]string{{"run.mounts"}, {"run.mounts"}}, keys)
	})
}
