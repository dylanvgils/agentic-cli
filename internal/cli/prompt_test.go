package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/sidecars"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/infra/secretstore"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox/microsandboxtest"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_ttyPrompter_TrustDir(t *testing.T) {
	t.Run("no tty returns hint to pass --trust-dir", func(t *testing.T) {
		// Act
		err := ttyPrompter{}.TrustDir("/example.test/project")

		// Assert
		require.Error(t, err)
		assert.Contains(t, err.Error(), "--trust-dir")
	})

	t.Run("tty answers y approves", func(t *testing.T) {
		// Arrange
		iostreamstest.StubIn(t, "y\n")
		logs := iostreamstest.StubErr(t)

		// Act
		err := ttyPrompter{terminal: true}.TrustDir("/example.test/project")

		// Assert
		require.NoError(t, err)
		assert.Contains(t, logs.String(), "trust directory /example.test/project? [y/N]")
	})

	t.Run("tty answers n refuses", func(t *testing.T) {
		// Arrange
		iostreamstest.StubIn(t, "n\n")
		iostreamstest.StubErr(t)

		// Act
		err := ttyPrompter{terminal: true}.TrustDir("/example.test/project")

		// Assert
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not trusted")
	})
}

func Test_describeDir(t *testing.T) {
	t.Run("plain dir is shown as is", func(t *testing.T) {
		// Arrange
		dir := t.TempDir()

		// Act
		got := describeDir(dir)

		// Assert
		assert.Equal(t, dir, got)
	})

	t.Run("symlinked dir shows where it leads", func(t *testing.T) {
		// Arrange
		if runtime.GOOS == "windows" {
			t.Skip("symlinks need privileges on windows")
		}
		resolved, err := filepath.EvalSymlinks(t.TempDir())
		require.NoError(t, err)
		link := filepath.Join(t.TempDir(), "sub")
		require.NoError(t, os.Symlink(resolved, link))

		// Act
		got := describeDir(link)

		// Assert
		assert.Equal(t, link+" (-> "+resolved+")", got)
	})
}

func Test_ttyPrompter_ApproveSettings(t *testing.T) {
	layer := agenticrc.Layer{Path: "/example.test/.agenticrc.toml", Config: &agenticrc.Config{}}
	removed := agenticrc.Layer{
		Path:    "/example.test/.agentic/tools",
		Config:  &agenticrc.Config{},
		Removed: "/example.test/.agenticrc.toml",
	}
	changed := []agenticrc.GuardedSetting{{Key: "run.mounts", Value: []string{"~/.example:/x:rw"}}}

	t.Run("no tty names the changed keys and hints to run interactively", func(t *testing.T) {
		// Act
		err := ttyPrompter{}.ApproveSettings(layer, changed)

		// Assert
		require.Error(t, err)
		assert.Contains(t, err.Error(), "(run.mounts); run interactively")
	})

	t.Run("tty answers y lists the settings and their diffs and approves", func(t *testing.T) {
		// Arrange
		iostreamstest.StubIn(t, "y\n")
		logs := iostreamstest.StubErr(t)
		settings := []agenticrc.GuardedSetting{
			{Key: "run.mounts", Value: []string{"~/.example:/x:rw"}, Effect: "example mounts effect"},
			{Key: "run.env", Value: []string(nil), Effect: "example env effect"},
			{
				Key:      "run.proxy.allowed_hosts",
				Value:    []string{"a.example.test", "c.example.test"},
				Effect:   "example hosts effect",
				Approved: []string{"a.example.test", "b.example.test"},
			},
		}

		// Act
		err := ttyPrompter{terminal: true}.ApproveSettings(layer, settings)

		// Assert
		require.NoError(t, err)
		want := "agentic: /example.test/.agenticrc.toml has changed settings that reach outside the container.\n" +
			"agentic: the agent can edit this file - approve only changes you made.\n" +
			"\n" +
			"=> run.mounts - example mounts effect\n" +
			"     ~/.example:/x:rw\n" +
			"\n" +
			"=> run.env (removed) - example env effect\n" +
			"\n" +
			"=> run.proxy.allowed_hosts - example hosts effect\n" +
			"     + c.example.test\n" +
			"     - b.example.test\n" +
			"     (1 unchanged)\n" +
			"\n" +
			"agentic: apply these settings? [y/N] "
		assert.Equal(t, want, logs.String())
	})

	t.Run("removed file is named as gone", func(t *testing.T) {
		// Arrange
		iostreamstest.StubIn(t, "y\n")
		logs := iostreamstest.StubErr(t)
		settings := []agenticrc.GuardedSetting{{Key: "run.env", Value: []string(nil), Effect: "example env effect"}}

		// Act
		err := ttyPrompter{terminal: true}.ApproveSettings(removed, settings)

		// Assert
		require.NoError(t, err)
		want := "agentic: /example.test/.agenticrc.toml is gone, which changes settings that reach outside the container.\n" +
			"agentic: the agent can remove this file - approve only changes you made.\n" +
			"\n" +
			"=> run.env (removed) - example env effect\n" +
			"\n" +
			"agentic: apply these settings? [y/N] "
		assert.Equal(t, want, logs.String())
	})

	t.Run("no tty names the removed file", func(t *testing.T) {
		// Act
		err := ttyPrompter{}.ApproveSettings(removed, changed)

		// Assert
		require.EqualError(t, err, "/example.test/.agenticrc.toml is gone, which changes settings that reach outside "+
			"the container or into its image (run.mounts); run interactively to approve this")
	})

	t.Run("warns about a tool name in use above the settings", func(t *testing.T) {
		// Arrange
		iostreamstest.StubIn(t, "y\n")
		logs := iostreamstest.StubErr(t)
		home := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(home, tools.ToolsDirName, "example"), 0o700))
		setting := agenticrc.GuardedSetting{
			Key:    "tools",
			Value:  []agenticrc.Tool{testTool("example")},
			Effect: "example effect",
		}
		prompter := ttyPrompter{terminal: true, home: home}

		// Act
		err := prompter.ApproveSettings(layer, []agenticrc.GuardedSetting{setting})

		// Assert
		require.NoError(t, err)
		assert.Contains(t, logs.String(), "approve only changes you made.\n"+
			"agentic: warning: example gets the data saved by the example you used before, logins included\n"+
			"\n"+
			"=> tools - example effect\n")
	})

	t.Run("tty answers n refuses", func(t *testing.T) {
		// Arrange
		iostreamstest.StubIn(t, "n\n")
		iostreamstest.StubErr(t)

		// Act
		err := ttyPrompter{terminal: true}.ApproveSettings(layer, changed)

		// Assert
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not approved")
	})

	t.Run("tty answers n names the removed file", func(t *testing.T) {
		// Arrange
		iostreamstest.StubIn(t, "n\n")
		iostreamstest.StubErr(t)

		// Act
		err := ttyPrompter{terminal: true}.ApproveSettings(removed, changed)

		// Assert
		require.EqualError(t, err, "settings in /example.test/.agenticrc.toml not approved")
	})

	buildSetting := agenticrc.GuardedSetting{
		Key:   "build.apt_packages",
		Value: []string{"example"},
		Phase: agenticrc.PhaseBuild,
	}
	sharedSetting := agenticrc.GuardedSetting{
		Key:   "namespace",
		Value: "last",
		Phase: agenticrc.PhaseAny,
	}
	note := "agentic: update may apply only some of the [build] settings; " +
		"run 'agentic build <tool>' to apply them all\n"
	question := "agentic: apply these settings? [y/N] "

	for _, tc := range []struct {
		name    string
		update  bool
		changed []agenticrc.GuardedSetting
		want    string
	}{
		{
			name:    "update with a changed build setting says it may apply only some",
			update:  true,
			changed: []agenticrc.GuardedSetting{buildSetting, sharedSetting},
			want:    "\n" + note + question,
		},
		{
			name:    "update without a changed build setting only asks",
			update:  true,
			changed: []agenticrc.GuardedSetting{sharedSetting},
			want:    "\n" + question,
		},
		{
			name:    "other commands only ask",
			changed: []agenticrc.GuardedSetting{buildSetting, sharedSetting},
			want:    "\n" + question,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			iostreamstest.StubIn(t, "y\n")
			logs := iostreamstest.StubErr(t)
			prompter := ttyPrompter{
				terminal: true,
				update:   tc.update,
			}

			// Act
			err := prompter.ApproveSettings(layer, tc.changed)

			// Assert
			require.NoError(t, err)
			_, afterSettings, _ := strings.Cut(logs.String(), "     last\n")
			assert.Equal(t, tc.want, afterSettings)
		})
	}
}

func Test_ttyPrompter_yesNo(t *testing.T) {
	for _, tc := range []struct {
		name     string
		terminal bool
		ask      func(ttyPrompter) bool
		wantLog  string
	}{
		{
			name:     "tool update asks on a tty",
			terminal: true,
			ask:      func(p ttyPrompter) bool { return p.OfferToolUpdate("claude", "1.2.3", "1.3.0") },
			wantLog:  "agentic: claude update available: 1.3.0 (current: 1.2.3) - update now? [y/N] ",
		},
		{
			name:    "tool update suggests the command without a tty",
			ask:     func(p ttyPrompter) bool { return p.OfferToolUpdate("claude", "1.2.3", "1.3.0") },
			wantLog: "agentic: claude update available: 1.3.0 (current: 1.2.3) - run: agentic update claude\n",
		},
		{
			name:     "upgrade asks on a tty",
			terminal: true,
			ask:      func(p ttyPrompter) bool { return p.OfferUpgrade("v1.0.0", "v1.1.0") },
			wantLog:  "agentic: new release available: v1.1.0 (current: v1.0.0) - update now? [y/N] ",
		},
		{
			name:    "upgrade suggests the command without a tty",
			ask:     func(p ttyPrompter) bool { return p.OfferUpgrade("v1.0.0", "v1.1.0") },
			wantLog: "agentic: new release available: v1.1.0 (current: v1.0.0) - run: agentic upgrade\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			iostreamstest.StubIn(t, "y\n")
			logs := iostreamstest.StubErr(t)

			// Act
			result := tc.ask(ttyPrompter{terminal: tc.terminal})

			// Assert
			assert.Equal(t, tc.terminal, result, "only a tty answer of y accepts")
			assert.Equal(t, tc.wantLog, logs.String())
		})
	}
}

// Test_confirmation runs every command that asks for each way to answer.
func Test_confirmation(t *testing.T) {
	// Keep the repo's own .agenticrc.toml out of the test
	t.Chdir(t.TempDir())
	stubMicrosandbox(t, &microsandboxtest.Fake{})

	for _, tc := range []struct {
		name       string
		setup      func(*testing.T) (done func() bool)
		cmd        *cobra.Command
		args       []string
		question   string
		kept       string
		noTerminal string // error without a terminal
		hint       string // log without a terminal, when that's no error
	}{
		{
			name:       "clean --data",
			setup:      setupCleanData,
			cmd:        cleanCmd,
			args:       []string{"claude"},
			question:   "agentic: remove the data of claude, including logins and sessions? [y/N] ",
			kept:       "agentic: kept the images and data\n",
			noTerminal: "kept the images and data; pass --yes to remove them",
		},
		{
			name:     "prune",
			setup:    setupPrune,
			cmd:      pruneCmd,
			question: "agentic: clear Docker's unused build cache, including builds outside agentic? [y/N] ",
			kept:     "=> build cache (kept)\n",
			hint:     "agentic: kept the build cache - run: agentic prune --yes to clear it\n=> build cache (kept)\n",
		},
		{
			name:       "namespace prune",
			setup:      setupNamespacePrune,
			cmd:        namespacePruneCmd,
			question:   "agentic: remove all images in namespace \"example\"? [y/N] ",
			kept:       "agentic: kept the images in namespace \"example\"\n",
			noTerminal: "kept the images in namespace \"example\"; pass --yes to remove them",
		},
		{
			name:  "volume remove --all",
			setup: setupVolumeRemoveAll,
			cmd:   volumeRemoveCmd,
			question: "agentic: volumes to remove:\n   gradle\n   maven\n" +
				"agentic: remove all agentic-managed volumes? [y/N] ",
			kept:       "agentic: kept the volumes\n",
			noTerminal: "kept the volumes; pass --yes to remove them",
		},
		{
			name:       "secret set",
			setup:      setupSecretSet,
			cmd:        secretSetCmd,
			args:       []string{"github"},
			question:   "agentic: secret github exists - replace it? [y/N] ",
			kept:       "agentic: kept secret github\n",
			noTerminal: "kept secret github; pass --yes to replace it",
		},
		{
			name:       "secret prune",
			setup:      setupSecretPrune,
			cmd:        secretPruneCmd,
			question:   "agentic: remove every stored secret? [y/N] ",
			kept:       "agentic: kept the stored secrets\n",
			noTerminal: "kept the stored secrets; pass --yes to remove them",
		},
		{
			name:       "aqua update",
			setup:      setupAquaUpdate,
			cmd:        aquaUpdateCmd,
			question:   "agentic: write these updates? [y/N] ",
			kept:       "agentic: kept the pinned versions\n",
			noTerminal: "kept the pinned versions; pass --yes to update them",
		},
	} {
		t.Run(tc.name+" with --yes acts without asking", func(t *testing.T) {
			// Arrange
			done := tc.setup(t)
			stubFlag(t, tc.cmd, yesFlagName, "true")
			iostreamstest.StubIn(t, "new-secret\n")
			logs := iostreamstest.StubErr(t)

			// Act
			err := tc.cmd.RunE(tc.cmd, tc.args)

			// Assert
			require.NoError(t, err)
			assert.True(t, done())
			assert.NotContains(t, logs.String(), tc.question)
		})

		t.Run(tc.name+" acts on y", func(t *testing.T) {
			// Arrange
			done := tc.setup(t)
			iostreamstest.StubTerminal(t, "y\nnew-secret\n")
			logs := iostreamstest.StubErr(t)

			// Act
			err := tc.cmd.RunE(tc.cmd, tc.args)

			// Assert
			require.NoError(t, err)
			assert.True(t, done())
			assert.Contains(t, logs.String(), tc.question)
		})

		t.Run(tc.name+" says what it kept on n", func(t *testing.T) {
			// Arrange
			done := tc.setup(t)
			iostreamstest.StubTerminal(t, "n\nnew-secret\n")
			logs := iostreamstest.StubErr(t)

			// Act
			err := tc.cmd.RunE(tc.cmd, tc.args)

			// Assert
			require.NoError(t, err)
			assert.False(t, done())
			assert.True(t, strings.HasSuffix(logs.String(), tc.question+tc.kept), logs.String())
		})

		t.Run(tc.name+" keeps everything without a terminal", func(t *testing.T) {
			// Arrange
			done := tc.setup(t)
			iostreamstest.StubIn(t, "y\nnew-secret\n")
			logs := iostreamstest.StubErr(t)

			// Act
			err := tc.cmd.RunE(tc.cmd, tc.args)

			// Assert
			if tc.noTerminal == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, tc.noTerminal)
			}
			assert.False(t, done())
			assert.True(t, strings.HasSuffix(logs.String(), tc.hint), logs.String())
			assert.NotContains(t, logs.String(), "[y/N]")
		})
	}
}

func Test_confirmed(t *testing.T) {
	t.Run("leaves the next line for the next prompt", func(t *testing.T) {
		// Arrange
		iostreamstest.StubIn(t, "y\nn\n")

		// Act
		first := confirmed()
		second := confirmed()

		// Assert
		assert.True(t, first)
		assert.False(t, second)
	})

	for _, tc := range []struct {
		name  string
		input string
		want  bool
	}{
		{name: "accepts uppercase and surrounding spaces", input: "  Y \n", want: true},
		{name: "accepts eof without newline", input: "y", want: true},
		{name: "declines empty input", input: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			iostreamstest.StubIn(t, tc.input)

			// Act
			result := confirmed()

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

// setupCleanData gives claude an image and data; done reports whether both are removed.
func setupCleanData(t *testing.T) func() bool {
	t.Helper()
	home := t.TempDir()
	stubToolHome(t, home)
	dataDir := filepath.Join(home, tools.ToolsDirName, "claude", "data")
	require.NoError(t, os.MkdirAll(dataDir, 0o700))
	stubFlag(t, cleanCmd, dataFlagName, "true")

	imageCleaned := false
	stubDocker(t, &dockertest.Fake{CleanImageFn: func(string) error {
		imageCleaned = true
		return nil
	}})

	return func() bool {
		_, err := os.Stat(dataDir)
		dataRemoved := errors.Is(err, fs.ErrNotExist)
		assert.Equal(t, dataRemoved, imageCleaned, "images and data go together")
		return dataRemoved
	}
}

// setupPrune stubs Docker; done reports whether the build cache is cleared.
func setupPrune(t *testing.T) func() bool {
	t.Helper()
	withTempToolHome(t)
	cachePruned := false
	stubDocker(t, &dockertest.Fake{PruneBuildCacheFn: func() (string, error) {
		cachePruned = true
		return "", nil
	}})
	return func() bool { return cachePruned }
}

// setupNamespacePrune puts an image in namespace example; done reports whether it's removed.
func setupNamespacePrune(t *testing.T) func() bool {
	t.Helper()
	withTempToolHome(t)
	stubFlag(t, namespacePruneCmd, "namespace", "example")
	image := &docker.ImageInfo{
		Image:     "example-claude",
		Namespace: "example",
		Tool:      "claude",
	}

	cleaned := false
	stubDocker(t, &dockertest.Fake{
		ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
			return []*docker.ImageInfo{image}, nil
		},
		CleanImageFn: func(string) error { cleaned = true; return nil },
	})
	return func() bool { return cleaned }
}

// setupVolumeRemoveAll creates two volumes; done reports whether any is removed.
func setupVolumeRemoveAll(t *testing.T) func() bool {
	t.Helper()
	stubFlag(t, volumeRemoveCmd, allFlagName, "true")
	removed := false
	stubDocker(t, &dockertest.Fake{
		ListVolumeNamesFn: func() ([]string, error) { return []string{"gradle", "maven"}, nil },
		RemoveVolumeFn:    func(string) error { removed = true; return nil },
	})
	return func() bool { return removed }
}

// setupSecretSet stores secret github; done reports whether it's now new-secret.
func setupSecretSet(t *testing.T) func() bool {
	t.Helper()
	stubSecretStore(t)
	_, err := secretStore.Set("github", []byte("old-secret"), secretstore.SetOptions{})
	require.NoError(t, err)

	return func() bool {
		value, _, err := secretStore.Get("github")
		require.NoError(t, err)
		return string(value) == "new-secret"
	}
}

// setupSecretPrune stores a secret; done reports whether none is left.
func setupSecretPrune(t *testing.T) func() bool {
	t.Helper()
	stubSecretStore(t)
	_, err := secretStore.Set("github", []byte("test-secret"), secretstore.SetOptions{})
	require.NoError(t, err)

	return func() bool {
		entries, err := secretStore.List()
		require.NoError(t, err)
		return len(entries) == 0
	}
}

// setupAquaUpdate pins an outdated package; done reports whether the pin is updated.
func setupAquaUpdate(t *testing.T) func() bool {
	t.Helper()
	stubSecretStore(t)
	withTempToolHome(t)
	dir := t.TempDir()
	t.Chdir(dir)
	writeRC(t, dir, "root = true\n[build]\naqua_packages = [\"example/tool@v1.0.0\"]\n")
	stubDocker(t, &dockertest.Fake{AquaUpdateFn: func(string) (string, error) {
		config := toolimage.AquaConfig([]string{"example/tool@v1.1.0"})
		return config + sidecars.AquaLogMarker + "\n", nil
	}})

	return func() bool {
		data, err := os.ReadFile(filepath.Join(dir, ".agenticrc.toml"))
		require.NoError(t, err)
		return strings.Contains(string(data), "example/tool@v1.1.0")
	}
}
