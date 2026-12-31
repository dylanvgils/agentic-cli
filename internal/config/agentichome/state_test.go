package agentichome

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadState(t *testing.T) {
	t.Run("hash-only approvals from before diffs are dropped", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		legacy := `{"approved_settings":{"/example.test/.agenticrc.toml":{"root":"abc"}}}`
		require.NoError(t, os.WriteFile(StateFile(home), []byte(legacy), 0o640))

		// Act
		state, err := LoadState(home)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, &State{}, state)
	})
}

func Test_State_Save(t *testing.T) {
	// Arrange
	home := t.TempDir()
	checked := time.Now().Truncate(time.Second)
	state := &State{TrustedDirs: []string{"/example.test"}, LastToolVersionCheck: map[string]time.Time{"claude": checked}}

	// Act
	err := state.Save(home)

	// Assert
	require.NoError(t, err)
	info, err := os.Stat(StateFile(home))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o640), info.Mode().Perm())
	reloaded, err := LoadState(home)
	require.NoError(t, err)
	assert.Equal(t, []string{"/example.test"}, reloaded.TrustedDirs)
	assert.True(t, checked.Equal(reloaded.LastToolVersionCheck["claude"]))
}

func Test_State_IsTrusted(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	projects := filepath.Join(base, "projects")
	for _, dir := range []string{"projects/foo", "other", "projects-evil"} {
		require.NoError(t, os.MkdirAll(filepath.Join(base, dir), 0o750))
	}
	cfg := &State{TrustedDirs: []string{projects}}

	for _, tc := range []struct {
		name string
		dir  string
		want bool
	}{
		{name: "exact match", dir: projects, want: true},
		{name: "parent match", dir: filepath.Join(projects, "foo"), want: true},
		{name: "no match", dir: filepath.Join(base, "other")},
		{name: "prefix without separator no match", dir: filepath.Join(base, "projects-evil")},
		{name: "missing dir is not trusted", dir: filepath.Join(projects, "missing")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := cfg.IsTrusted(tc.dir)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}

	t.Run("entry with a trailing separator still matches", func(t *testing.T) {
		// Arrange
		cfg := &State{TrustedDirs: []string{projects + string(filepath.Separator)}}

		// Act
		result := cfg.IsTrusted(filepath.Join(projects, "foo"))

		// Assert
		assert.True(t, result)
	})

	t.Run("symlink dir matches", func(t *testing.T) {
		// Arrange
		link := filepath.Join(t.TempDir(), "link")
		symlinkOrSkip(t, projects, link)

		// Act
		result := cfg.IsTrusted(link)

		// Assert
		assert.True(t, result, "symlinked dir should be trusted when its target is trusted")
	})

	t.Run("entry that is a symlink is compared as stored", func(t *testing.T) {
		// Arrange
		link := filepath.Join(t.TempDir(), "link")
		symlinkOrSkip(t, filepath.Join(base, "other"), link)
		cfg := &State{TrustedDirs: []string{link}}

		// Act
		result := cfg.IsTrusted(filepath.Join(base, "other"))

		// Assert
		assert.False(t, result, "an entry the agent can retarget must not trust where it points")
	})
}

func Test_State_Trust(t *testing.T) {
	t.Run("appends and persists", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		dir, err := filepath.EvalSymlinks(t.TempDir())
		require.NoError(t, err)
		cfg := &State{}

		// Act
		err = cfg.Trust(dir, home)

		// Assert
		require.NoError(t, err)
		reloaded, err := LoadState(home)
		require.NoError(t, err)
		assert.Equal(t, []string{dir}, reloaded.TrustedDirs)
	})

	t.Run("dir that can't be resolved is not trusted", func(t *testing.T) {
		// Arrange
		cfg := &State{}

		// Act
		err := cfg.Trust(filepath.Join(t.TempDir(), "missing"), t.TempDir())

		// Assert
		require.Error(t, err)
		assert.Empty(t, cfg.TrustedDirs)
	})

	t.Run("symlinked dir is stored by its real path, so retargeting it needs a new approval", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		approved, err := filepath.EvalSymlinks(t.TempDir())
		require.NoError(t, err)
		link := filepath.Join(t.TempDir(), "sub")
		symlinkOrSkip(t, approved, link)
		cfg := &State{}

		// Act
		err = cfg.Trust(link, home)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{approved}, cfg.TrustedDirs)
		require.NoError(t, os.Remove(link))
		require.NoError(t, os.Symlink(t.TempDir(), link))
		assert.False(t, cfg.IsTrusted(link), "a retargeted link must not inherit the old approval")
	})
}

func Test_State_ApprovedSettingsOf(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".agenticrc.toml")
	records := map[string]agenticrc.ApprovalRecord{"run.mounts": {Hash: "example-hash"}}

	t.Run("returns what was approved for the file", func(t *testing.T) {
		// Arrange
		cfg := &State{}
		require.NoError(t, cfg.SaveApprovals(path, records, t.TempDir()))

		// Act
		approved := cfg.ApprovedSettingsOf(path)

		// Assert
		assert.Equal(t, records, approved)
	})

	t.Run("config file linked to an approved one needs its own approval", func(t *testing.T) {
		// Arrange
		cfg := &State{}
		require.NoError(t, cfg.SaveApprovals(path, records, t.TempDir()))
		planted := filepath.Join(t.TempDir(), ".agenticrc.toml")
		symlinkOrSkip(t, path, planted)

		// Act
		approved := cfg.ApprovedSettingsOf(planted)

		// Assert
		assert.Nil(t, approved)
	})

	t.Run("approved file reached through a linked dir keeps its approval", func(t *testing.T) {
		// Arrange
		cfg := &State{}
		require.NoError(t, cfg.SaveApprovals(path, records, t.TempDir()))
		link := filepath.Join(t.TempDir(), "link")
		symlinkOrSkip(t, filepath.Dir(path), link)

		// Act
		approved := cfg.ApprovedSettingsOf(filepath.Join(link, ".agenticrc.toml"))

		// Assert
		assert.Equal(t, records, approved)
	})
}

func Test_State_SaveApprovals(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	rcPath := agenticrc.RCPath(dir)
	records := map[string]agenticrc.ApprovalRecord{"namespace": {Hash: "example-hash", Value: json.RawMessage(`"work"`)}}

	for _, tc := range []struct {
		name  string
		saved map[string]map[string]agenticrc.ApprovalRecord
		path  string
		// approved is what gets saved
		approved map[string]agenticrc.ApprovalRecord
		want     map[string]map[string]agenticrc.ApprovalRecord
	}{
		{
			name:     "saves the records of a config file",
			path:     rcPath,
			approved: records,
			want:     map[string]map[string]agenticrc.ApprovalRecord{rcPath: records},
		},
		{
			name:     "saves the records of a tools dir under its config file",
			path:     agenticrc.ToolsPath(dir),
			approved: records,
			want:     map[string]map[string]agenticrc.ApprovalRecord{rcPath: records},
		},
		{
			name:     "deletes an empty record",
			saved:    map[string]map[string]agenticrc.ApprovalRecord{rcPath: records},
			path:     rcPath,
			approved: map[string]agenticrc.ApprovalRecord{},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			toolHome := t.TempDir()
			cfg := &State{SettingApprovals: tc.saved}

			// Act
			err := cfg.SaveApprovals(tc.path, tc.approved, toolHome)

			// Assert
			require.NoError(t, err)
			reloaded, err := LoadState(toolHome)
			require.NoError(t, err)
			assert.Equal(t, tc.want, reloaded.SettingApprovals)
		})
	}
}

func Test_State_layerCanChangeContext(t *testing.T) {
	path := agenticrc.RCPath(t.TempDir())

	for _, tc := range []struct {
		name string
		// approved is the key approved before, if any
		approved string
		config   agenticrc.Config
		want     bool
	}{
		{name: "nothing set or approved"},
		{
			name:   "sets a context",
			config: agenticrc.Config{DockerContext: "prod"},
			want:   true,
		},
		{
			name:     "lost its context",
			approved: agenticrc.DockerContextSetting,
			want:     true,
		},
		{
			name:   "new root",
			config: agenticrc.Config{Root: true},
			want:   true,
		},
		{
			name:     "approved root",
			approved: agenticrc.RootSetting,
			config:   agenticrc.Config{Root: true},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			state := &State{}
			records := map[string]agenticrc.ApprovalRecord{tc.approved: {Hash: "example-hash"}}
			require.NoError(t, state.SaveApprovals(path, records, t.TempDir()))
			layer := agenticrc.Layer{
				Path:   path,
				Config: &tc.config,
			}

			// Act
			canChange := state.layerCanChangeContext(layer)

			// Assert
			assert.Equal(t, tc.want, canChange)
		})
	}
}

func TestStateFile(t *testing.T) {
	// Act
	path := StateFile("/example.test/agentic")

	// Assert
	assert.Equal(t, filepath.Join("/example.test/agentic", "state.json"), path)
}

func Test_State_MarkToolChecked(t *testing.T) {
	at := time.Now().Add(-time.Minute).Truncate(time.Second)

	t.Run("saves timestamp when none recorded", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		state := &State{}

		// Act
		err := state.MarkToolChecked("claude", at, home)

		// Assert
		require.NoError(t, err)
		reloaded, err := LoadState(home)
		require.NoError(t, err)
		assert.True(t, at.Equal(reloaded.LastToolVersionCheck["claude"]))
	})

	t.Run("keeps other tools' timestamps", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		other := at.Add(-2 * time.Hour)
		state := &State{LastToolVersionCheck: map[string]time.Time{"copilot": other}}

		// Act
		err := state.MarkToolChecked("claude", at, home)

		// Assert
		require.NoError(t, err)
		reloaded, err := LoadState(home)
		require.NoError(t, err)
		assert.True(t, at.Equal(reloaded.LastToolVersionCheck["claude"]))
		assert.True(t, other.Equal(reloaded.LastToolVersionCheck["copilot"]))
	})
}

func Test_State_MarkBaseChecked(t *testing.T) {
	// Arrange
	home := t.TempDir()
	at := time.Now().Add(-time.Minute).Truncate(time.Second)
	other := at.Add(-2 * time.Hour)
	state := &State{LastBaseCheck: map[string]time.Time{"agentic-pi": other}}

	// Act
	err := state.MarkBaseChecked("agentic-claude", at, home)

	// Assert
	require.NoError(t, err)
	reloaded, err := LoadState(home)
	require.NoError(t, err)
	assert.True(t, at.Equal(reloaded.LastBaseCheck["agentic-claude"]))
	assert.True(t, other.Equal(reloaded.LastBaseCheck["agentic-pi"]))
}
