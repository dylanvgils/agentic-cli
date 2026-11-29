package run

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveDockerContext(t *testing.T) {
	contextLayer := func(dir string) agenticrc.Layer {
		return agenticrc.Layer{Path: filepath.Join(dir, ".agenticrc.toml"), Config: &agenticrc.Config{DockerContext: "prod"}}
	}
	// contextProject returns dir's project with layer as its only config file
	contextProject := func(dir string, layer agenticrc.Layer) agenticrc.Project {
		return agenticrc.Project{WorkDir: dir, Layers: []agenticrc.Layer{layer}, Config: layer.Config}
	}

	t.Run("context set in the dir's own config asks for trust", func(t *testing.T) {
		// Arrange
		dir := t.TempDir()
		p := &fakePrompter{trustDir: func(string) error { return errors.New("directory not trusted") }}

		// Act
		_, err := ResolveDockerContext("", contextProject(dir, contextLayer(dir)), t.TempDir(), false, p)

		// Assert
		require.EqualError(t, err, "directory not trusted")
		assert.Equal(t, []string{dir}, p.trustAsked)
	})

	t.Run("context set in a parent dir's config asks for approval, not trust, and is returned", func(t *testing.T) {
		// Arrange
		parent := t.TempDir()
		dir := filepath.Join(parent, "project")
		p := &fakePrompter{}

		// Act
		dockerContext, err := ResolveDockerContext("", contextProject(dir, contextLayer(parent)), t.TempDir(), false, p)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "prod", dockerContext)
		assert.Empty(t, p.trustAsked)
		assert.Equal(t, [][]string{{"docker_context"}}, p.settingsAsked)
	})

	t.Run("trusted dir still approves its changed settings", func(t *testing.T) {
		// Arrange
		dir := t.TempDir()
		p := &fakePrompter{approveSettings: func(agenticrc.Layer, []agenticrc.GuardedSetting) error { return errors.New("settings not approved") }}

		// Act
		_, err := ResolveDockerContext("", contextProject(dir, contextLayer(dir)), t.TempDir(), true, p)

		// Assert
		require.EqualError(t, err, "settings not approved")
		assert.Equal(t, [][]string{{"docker_context"}}, p.settingsAsked)
	})

	t.Run("config without a context does not ask", func(t *testing.T) {
		// Arrange
		dir := t.TempDir()
		layer := agenticrc.Layer{Path: filepath.Join(dir, ".agenticrc.toml"), Config: &agenticrc.Config{}}
		p := &fakePrompter{}

		// Act
		dockerContext, err := ResolveDockerContext("", contextProject(dir, layer), t.TempDir(), false, p)

		// Assert
		require.NoError(t, err)
		assert.Empty(t, dockerContext)
		assert.Empty(t, p.trustAsked)
		assert.Empty(t, p.settingsAsked)
	})

	t.Run("the flag wins without asking", func(t *testing.T) {
		// Arrange
		dir := t.TempDir()
		p := &fakePrompter{}

		// Act
		dockerContext, err := ResolveDockerContext("example", contextProject(dir, contextLayer(dir)), t.TempDir(), false, p)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "example", dockerContext)
		assert.Empty(t, p.trustAsked)
		assert.Empty(t, p.settingsAsked)
	})
}

func Test_checkTrust(t *testing.T) {
	t.Run("already trusted skips prompt", func(t *testing.T) {
		// Arrange
		toolHome := t.TempDir()
		dir := t.TempDir()
		cfg := &agentichome.State{}
		require.NoError(t, cfg.Trust(dir, toolHome))
		p := &fakePrompter{}

		// Act
		err := checkTrust(dir, toolHome, false, p)

		// Assert
		require.NoError(t, err)
		assert.Empty(t, p.trustAsked)
	})

	t.Run("trust flag trusts without prompting", func(t *testing.T) {
		// Arrange
		toolHome := t.TempDir()
		dir, err := filepath.EvalSymlinks(t.TempDir())
		require.NoError(t, err)
		p := &fakePrompter{}

		// Act
		err = checkTrust(dir, toolHome, true, p)

		// Assert
		require.NoError(t, err)
		assert.Empty(t, p.trustAsked)
		cfg, err := agentichome.LoadState(toolHome)
		require.NoError(t, err)
		assert.Contains(t, cfg.TrustedDirs, dir)
	})

	t.Run("approved prompt trusts dir", func(t *testing.T) {
		// Arrange
		toolHome := t.TempDir()
		dir, err := filepath.EvalSymlinks(t.TempDir())
		require.NoError(t, err)
		p := &fakePrompter{}

		// Act
		err = checkTrust(dir, toolHome, false, p)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{dir}, p.trustAsked)
		cfg, err := agentichome.LoadState(toolHome)
		require.NoError(t, err)
		assert.Contains(t, cfg.TrustedDirs, dir)
	})

	t.Run("refused prompt returns its error and saves nothing", func(t *testing.T) {
		// Arrange
		toolHome := t.TempDir()
		dir := t.TempDir()
		p := &fakePrompter{trustDir: func(string) error { return errors.New("directory not trusted") }}

		// Act
		err := checkTrust(dir, toolHome, false, p)

		// Assert
		require.EqualError(t, err, "directory not trusted")
		cfg, err := agentichome.LoadState(toolHome)
		require.NoError(t, err)
		assert.NotContains(t, cfg.TrustedDirs, dir)
	})
}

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
