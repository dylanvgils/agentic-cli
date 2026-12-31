package agentichome

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome/agentichometest"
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
			project := agenticrc.Project{Layers: layers, Config: layers[1].Config}
			approver := &agentichometest.Approver{}

			// Act
			approved, err := CheckSettings(project, toolHome, tc.phase, approver)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, approver.SettingsAsked)
			assert.Equal(t, Approved{project: project}, approved)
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
		refuse := &agentichometest.Approver{ApproveErr: errors.New("settings not approved")}

		// Act
		_, err := CheckSettings(agenticrc.Project{Layers: []agenticrc.Layer{layer}}, toolHome, agenticrc.PhaseBuild, refuse)

		// Assert
		require.EqualError(t, err, "settings not approved")
		state, err := LoadState(toolHome)
		require.NoError(t, err)
		assert.Nil(t, state.ApprovedSettingsOf(layer.Path))
	})
}

func TestCheckSettings_removedFile(t *testing.T) {
	const (
		rcName    = ".agenticrc.toml"
		toolName  = ".agentic/tools/testtool.toml"
		proxyOn   = "[run.proxy]\nenabled = true\n"
		buildRun  = "[build]\napt_packages = [\"jq\"]\n" + proxyOn
		toolsOnly = "[install]\nurl = \"https://example.test/install.sh\"\n" +
			"checksum = \"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\"\n" +
			"version_command = \"testtool --version\"\n"
	)

	for _, tc := range []struct {
		name   string
		remove func(t *testing.T, path string)
	}{
		{
			name: "deleted",
			remove: func(t *testing.T, path string) {
				require.NoError(t, os.Remove(path))
			},
		},
		{
			name: "renamed",
			remove: func(t *testing.T, path string) {
				require.NoError(t, os.Rename(path, path+".bak"))
			},
		},
		{
			name: "replaced by a dir",
			remove: func(t *testing.T, path string) {
				require.NoError(t, os.Remove(path))
				require.NoError(t, os.Mkdir(path, 0o755))
			},
		},
		{
			name: "replaced by a dangling symlink",
			remove: func(t *testing.T, path string) {
				require.NoError(t, os.Remove(path))
				symlinkOrSkip(t, path+".missing", path)
			},
		},
	} {
		t.Run(tc.name+" asks for the removed settings", func(t *testing.T) {
			// Arrange
			dir, toolHome := t.TempDir(), t.TempDir()
			path := writeFile(t, dir, rcName, proxyOn)
			checkDir(t, dir, toolHome, agenticrc.PhaseRun)
			tc.remove(t, path)

			// Act
			approver := checkDir(t, dir, toolHome, agenticrc.PhaseRun)

			// Assert
			assert.Equal(t, [][]string{{"run.proxy.enabled"}}, approver.SettingsAsked)
			assert.Equal(t, []string{path}, approver.RemovedAsked)
		})
	}

	t.Run("an approved removal doesn't ask again and leaves no record", func(t *testing.T) {
		// Arrange
		dir, toolHome := t.TempDir(), t.TempDir()
		path := writeFile(t, dir, rcName, proxyOn)
		checkDir(t, dir, toolHome, agenticrc.PhaseRun)
		require.NoError(t, os.Remove(path))
		checkDir(t, dir, toolHome, agenticrc.PhaseRun)

		// Act
		approver := checkDir(t, dir, toolHome, agenticrc.PhaseRun)

		// Assert
		assert.Empty(t, approver.SettingsAsked)
		state, err := LoadState(toolHome)
		require.NoError(t, err)
		assert.Empty(t, state.SettingApprovals)
	})

	t.Run("a parent dir's file asks", func(t *testing.T) {
		// Arrange
		parent, toolHome := t.TempDir(), t.TempDir()
		path := writeFile(t, parent, rcName, proxyOn)
		writeFile(t, parent, "project/"+rcName, "namespace = \"example\"\n")
		dir := filepath.Join(parent, "project")
		checkDir(t, dir, toolHome, agenticrc.PhaseRun)
		require.NoError(t, os.Remove(path))

		// Act
		approver := checkDir(t, dir, toolHome, agenticrc.PhaseRun)

		// Assert
		assert.Equal(t, []string{path}, approver.RemovedAsked)
	})

	t.Run("a file above root = true doesn't ask", func(t *testing.T) {
		// Arrange
		parent, toolHome := t.TempDir(), t.TempDir()
		path := writeFile(t, parent, rcName, proxyOn)
		checkDir(t, parent, toolHome, agenticrc.PhaseRun)
		writeFile(t, parent, "project/"+rcName, "root = true\n")
		dir := filepath.Join(parent, "project")
		checkDir(t, dir, toolHome, agenticrc.PhaseRun)
		require.NoError(t, os.Remove(path))

		// Act
		approver := checkDir(t, dir, toolHome, agenticrc.PhaseRun)

		// Assert
		assert.Empty(t, approver.SettingsAsked)
	})

	t.Run("a project that never had a file doesn't ask", func(t *testing.T) {
		// Act
		approver := checkDir(t, t.TempDir(), t.TempDir(), agenticrc.PhaseRun)

		// Assert
		assert.Empty(t, approver.SettingsAsked)
	})

	t.Run("a refusal keeps the record", func(t *testing.T) {
		// Arrange
		dir, toolHome := t.TempDir(), t.TempDir()
		path := writeFile(t, dir, rcName, proxyOn)
		checkDir(t, dir, toolHome, agenticrc.PhaseRun)
		require.NoError(t, os.Remove(path))
		before, err := LoadState(toolHome)
		require.NoError(t, err)
		project, err := agenticrc.Load(dir)
		require.NoError(t, err)

		// Act
		_, err = CheckSettings(project, toolHome, agenticrc.PhaseRun, agentichometest.Refusing())

		// Assert
		require.EqualError(t, err, "settings not approved")
		after, err := LoadState(toolHome)
		require.NoError(t, err)
		assert.Equal(t, before, after)
	})

	t.Run("build asks for its own settings and leaves the run ones for a run", func(t *testing.T) {
		// Arrange
		dir, toolHome := t.TempDir(), t.TempDir()
		path := writeFile(t, dir, rcName, buildRun)
		checkDir(t, dir, toolHome, agenticrc.PhaseBuild)
		checkDir(t, dir, toolHome, agenticrc.PhaseRun)
		require.NoError(t, os.Remove(path))

		// Act
		approver := checkDir(t, dir, toolHome, agenticrc.PhaseBuild)

		// Assert
		assert.Equal(t, [][]string{{"build.apt_packages"}}, approver.SettingsAsked)
		state, err := LoadState(toolHome)
		require.NoError(t, err)
		left := state.ApprovedSettingsOf(path)
		assert.Len(t, left, 1)
		assert.Contains(t, left, "run.proxy.enabled")
	})

	t.Run("a removed .agentic dir reached through a linked dir asks", func(t *testing.T) {
		// Arrange
		dir, toolHome := t.TempDir(), t.TempDir()
		writeFile(t, dir, toolName, toolsOnly)
		link := filepath.Join(t.TempDir(), "link")
		symlinkOrSkip(t, dir, link)
		checkDir(t, link, toolHome, agenticrc.PhaseRun)
		require.NoError(t, os.RemoveAll(filepath.Join(dir, ".agentic")))

		// Act
		approver := checkDir(t, link, toolHome, agenticrc.PhaseRun)

		// Assert
		assert.Equal(t, [][]string{{"tools"}}, approver.SettingsAsked)
		assert.Equal(t, []string{agenticrc.ToolsPath(link)}, approver.RemovedAsked)
	})

	t.Run("a new config file doesn't ask for unchanged tools", func(t *testing.T) {
		// Arrange
		dir, toolHome := t.TempDir(), t.TempDir()
		writeFile(t, dir, toolName, toolsOnly)
		checkDir(t, dir, toolHome, agenticrc.PhaseRun)
		writeFile(t, dir, rcName, proxyOn)

		// Act
		approver := checkDir(t, dir, toolHome, agenticrc.PhaseRun)

		// Assert
		assert.Equal(t, [][]string{{"run.proxy.enabled"}}, approver.SettingsAsked)
		assert.Equal(t, []string{""}, approver.RemovedAsked)
	})

	t.Run("a removed config file doesn't ask for unchanged tools", func(t *testing.T) {
		// Arrange
		dir, toolHome := t.TempDir(), t.TempDir()
		writeFile(t, dir, toolName, toolsOnly)
		path := writeFile(t, dir, rcName, proxyOn)
		checkDir(t, dir, toolHome, agenticrc.PhaseRun)
		require.NoError(t, os.Remove(path))

		// Act
		approver := checkDir(t, dir, toolHome, agenticrc.PhaseRun)

		// Assert
		assert.Equal(t, [][]string{{"run.proxy.enabled"}}, approver.SettingsAsked)
		assert.Equal(t, []string{path}, approver.RemovedAsked)
	})
}

// checkDir approves the project in dir for phase and returns what was asked.
func checkDir(t *testing.T, dir, toolHome string, phase agenticrc.Phase) *agentichometest.Approver {
	t.Helper()
	project, err := agenticrc.Load(dir)
	require.NoError(t, err)

	approver := &agentichometest.Approver{}
	_, err = CheckSettings(project, toolHome, phase, approver)
	require.NoError(t, err)
	return approver
}
