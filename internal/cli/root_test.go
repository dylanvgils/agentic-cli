package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_checkDocker(t *testing.T) {
	// childOf returns a command named use under a fake root, so it isn't the root itself.
	childOf := func(use string) *cobra.Command {
		cmd := &cobra.Command{Use: use}
		(&cobra.Command{Use: "agentic"}).AddCommand(cmd)
		return cmd
	}

	for _, tc := range []struct {
		name string
		cmd  *cobra.Command
	}{
		{name: "root command", cmd: rootCmd},
		{name: "completion command", cmd: childOf("completion")},
		{name: "shell completion", cmd: childOf(cobra.ShellCompRequestCmd)},
		{name: "aliases command", cmd: aliasesCmd},
		{name: "config command", cmd: configCmd},
		{name: "help command", cmd: childOf("help")},
		// migrate only touches the filesystem under TOOL_HOME, no Docker needed
		{name: "migrate command", cmd: migrateCmd},
	} {
		t.Run(tc.name+" skips check", func(t *testing.T) {
			// Arrange
			stubDocker(t, &dockertest.Fake{CheckDaemonFn: func() error {
				return errors.New("should not be called")
			}})

			// Act
			err := checkDocker(tc.cmd, nil)

			// Assert
			require.NoError(t, err)
		})
	}

	t.Run("other commands return the check's error", func(t *testing.T) {
		// Arrange
		stubDocker(t, &dockertest.Fake{CheckDaemonFn: func() error {
			return docker.ErrDaemonNotRunning
		}})

		// Act
		err := checkDocker(buildCmd, nil)

		// Assert
		assert.Equal(t, docker.ErrDaemonNotRunning, err)
	})
}

func Test_needsDocker(t *testing.T) {
	for _, tc := range []struct {
		name string
		cmd  *cobra.Command
		want bool
	}{
		{name: "proxy log", cmd: proxyLogCmd},
		{
			name: "proxy build",
			cmd:  proxyBuildCmd,
			want: true,
		},
		{
			name: "proxy update",
			cmd:  proxyUpdateCmd,
			want: true,
		},
		{
			name: "proxy clean",
			cmd:  proxyCleanCmd,
			want: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got := needsDocker(tc.cmd)

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}

func Test_checkGit(t *testing.T) {
	runCmd := &cobra.Command{Use: "run"}
	// No git on PATH, so every check that runs fails
	t.Setenv("PATH", t.TempDir())

	for _, tc := range []struct {
		name string
		cmd  *cobra.Command
		args []string
	}{
		{name: "non-run command", cmd: buildCmd, args: []string{"claude"}},
		{name: "no args", cmd: runCmd},
		{name: "unknown tool", cmd: runCmd, args: []string{"bogus"}},
		// opencode has no marketplaces script; toolNeedsMarketplaceSync covers the other branches
		{name: "tool that doesn't need marketplace sync", cmd: runCmd, args: []string{"opencode"}},
	} {
		t.Run(tc.name+" skips check", func(t *testing.T) {
			// Arrange
			t.Chdir(t.TempDir())

			// Act
			err := checkGit(tc.cmd, tc.args)

			// Assert
			require.NoError(t, err)
		})
	}

	t.Run("marketplace-capable tool with marketplaces configured calls check", func(t *testing.T) {
		// Arrange
		dir := t.TempDir()
		rcContent := "[[marketplaces]]\nname = \"acme\"\nurl = \"git@example.com:acme.git\"\n"
		writeRC(t, dir, rcContent)
		t.Chdir(dir)

		// Act
		err := checkGit(runCmd, []string{"claude"})

		// Assert
		assert.ErrorContains(t, err, "git not found on PATH")
	})
}

func Test_resolveContext(t *testing.T) {
	t.Run("flag wins without asking to trust the workspace config", func(t *testing.T) {
		// Arrange
		dir := t.TempDir()
		writeRC(t, dir, `docker_context = "other"`)
		t.Chdir(dir)
		restoreDockerContext(t)
		stubToolHome(t, t.TempDir())
		cmd := &cobra.Command{}
		cmd.Flags().String("docker-context", "", "")
		require.NoError(t, cmd.Flags().Set("docker-context", "prod"))

		// Act
		err := resolveContext(cmd)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "prod", dockerClient.Context())
	})

	t.Run("context from an untrusted workspace config is refused", func(t *testing.T) {
		// Arrange
		dir := t.TempDir()
		writeRC(t, dir, `docker_context = "prod"`)
		t.Chdir(dir)
		stubToolHome(t, t.TempDir())
		cmd := newContextCmd(t, "volume")

		// Act
		err := resolveContext(cmd)

		// Assert
		assert.ErrorContains(t, err, "is not trusted")
	})
}

func Test_resolveContext_unreadableConfig(t *testing.T) {
	dir, home := t.TempDir(), t.TempDir()
	writeRC(t, dir, "[[[")
	config := []byte(`{"docker_context":"machine"}`)
	require.NoError(t, os.WriteFile(agentichome.ConfigFile(home), config, 0o600))
	t.Chdir(dir)
	stubToolHome(t, home)

	for _, tc := range []struct {
		name        string
		use         string
		flag        string
		wantErr     bool
		wantContext string
	}{
		{
			name:        "stops a Docker command before it picks a context",
			use:         "volume",
			wantErr:     true,
			wantContext: "unchanged",
		},
		{
			name:        "leaves other commands the machine-wide context",
			use:         "upgrade",
			wantContext: "machine",
		},
		{
			name:        "doesn't matter with --docker-context",
			use:         "volume",
			flag:        "prod",
			wantContext: "prod",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			stubDocker(t, &dockertest.Fake{ContextName: "unchanged"})
			cmd := newContextCmd(t, tc.use)
			require.NoError(t, cmd.Flags().Set("docker-context", tc.flag))

			// Act
			err := resolveContext(cmd)

			// Assert
			assert.Equal(t, tc.wantErr, err != nil)
			assert.Equal(t, tc.wantContext, dockerClient.Context())
		})
	}
}

func Test_resolveContext_unapproved(t *testing.T) {
	dir, home := t.TempDir(), t.TempDir()
	writeRC(t, dir, "root = true")
	config := []byte(`{"docker_context":"machine"}`)
	require.NoError(t, os.WriteFile(agentichome.ConfigFile(home), config, 0o600))
	t.Chdir(dir)
	stubToolHome(t, home)
	warning := "agentic: warning: the Docker context may not be the project's, run `agentic ps` to see why\n"

	for _, tc := range []struct {
		use      string
		wantLogs string
	}{
		{use: cobra.ShellCompRequestCmd},
		{use: "completion"},
		{use: "version"},
		{use: "config"},
		{use: "aliases", wantLogs: warning},
		{use: "instructions", wantLogs: warning},
		{use: "status", wantLogs: warning},
	} {
		t.Run(tc.use+" uses the machine-wide context without asking", func(t *testing.T) {
			// Arrange
			cmd := newContextCmd(t, tc.use)
			iostreamstest.StubTerminal(t, "")
			logs := iostreamstest.StubErr(t)

			// Act
			err := resolveContext(cmd)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, "machine", dockerClient.Context())
			assert.Equal(t, tc.wantLogs, logs.String())
		})
	}
}

func Test_resolveContext_brokenHomeConfig(t *testing.T) {
	// Arrange
	dir, home := t.TempDir(), t.TempDir()
	writeRC(t, dir, `docker_context = "prod"`)
	t.Chdir(dir)
	stubToolHome(t, home)
	project, err := agenticrc.Load(dir)
	require.NoError(t, err)
	_, err = agentichome.CheckContextTrust(project, home, true, acceptingPrompter{})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(agentichome.ConfigFile(home), []byte("[[["), 0o600))
	cmd := newContextCmd(t, "status")

	// Act
	err = resolveContext(cmd)

	// Assert - the approved project context doesn't need agentic.json
	require.NoError(t, err)
	assert.Equal(t, "prod", dockerClient.Context())
}

func Test_resolveContext_unmigratedConfig(t *testing.T) {
	home := t.TempDir()
	legacy := []byte(`{"trusted_dirs":["/example/other"]}`)
	require.NoError(t, os.WriteFile(agentichome.ConfigFile(home), legacy, 0o600))
	t.Chdir(t.TempDir())
	stubToolHome(t, home)

	for _, use := range noMigrateCmds {
		t.Run(use+" still works", func(t *testing.T) {
			// Arrange
			cmd := newContextCmd(t, use)

			// Act
			err := resolveContext(cmd)

			// Assert
			require.NoError(t, err)
		})
	}
}

func Test_readConfig(t *testing.T) {
	dir, home := t.TempDir(), t.TempDir()
	t.Chdir(dir)
	stubToolHome(t, home)

	t.Run("returns the project", func(t *testing.T) {
		// Act
		project, err := readConfig(&cobra.Command{})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, dir, project.WorkDir)
	})

	for _, path := range []string{
		agenticrc.RCPath(dir),
		agentichome.ConfigFile(home),
		agentichome.StateFile(home),
	} {
		t.Run("names a broken "+filepath.Base(path), func(t *testing.T) {
			// Arrange
			require.NoError(t, os.WriteFile(path, []byte("[[["), 0o600))
			t.Cleanup(func() { _ = os.Remove(path) })

			// Act
			_, err := readConfig(&cobra.Command{})

			// Assert
			assert.ErrorContains(t, err, path)
		})
	}
}

func Test_persistentPreRunE(t *testing.T) {
	// Keep the repo's own .agenticrc.toml out of the test
	t.Chdir(t.TempDir())

	t.Run("loads the project onto the command's context and creates agentic.json", func(t *testing.T) {
		// Arrange
		home := filepath.Join(t.TempDir(), "home")
		stubToolHome(t, home)
		cmd := newContextCmd(t, "status")

		// Act
		err := persistentPreRunE(cmd, nil)

		// Assert
		require.NoError(t, err)
		_, ok := cmd.Context().Value(projectKey{}).(loadedProject)
		assert.True(t, ok)
		assert.FileExists(t, agentichome.ConfigFile(home))
	})

	t.Run("bare command group skips the Docker check", func(t *testing.T) {
		// Arrange
		restoreDockerContext(t)
		stubToolHome(t, filepath.Join(t.TempDir(), "home"))
		stubDocker(t, &dockertest.Fake{CheckDaemonFn: func() error {
			return docker.ErrDaemonNotRunning
		}})

		// Act
		err := persistentPreRunE(volumeCmd, nil)

		// Assert
		require.NoError(t, err)
	})

	t.Run("migrates before checking trust for the context", func(t *testing.T) {
		// Arrange
		dir := t.TempDir()
		writeRC(t, dir, `docker_context = "prod"`)
		t.Chdir(dir)
		home := t.TempDir()
		legacy := `{"trusted_dirs":["/example/other"]}`
		require.NoError(t, os.WriteFile(agentichome.ConfigFile(home), []byte(legacy), 0o644))
		stubToolHome(t, home)
		cmd := newContextCmd(t, "volume")
		wantErr := fmt.Sprintf("directory %s is not trusted; run interactively or pass --trust-dir to approve", describeDir(dir))

		// Act
		err := persistentPreRunE(cmd, nil)

		// Assert
		require.EqualError(t, err, wantErr)
		state, err := agentichome.LoadState(home)
		require.NoError(t, err)
		assert.Equal(t, []string{"/example/other"}, state.TrustedDirs)
	})

	t.Run("migration failure aborts the command", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(home, ".migrations.json"), []byte("not json"), 0o644))
		stubToolHome(t, home)
		cmd := newContextCmd(t, "status")

		// Act
		err := persistentPreRunE(cmd, nil)

		// Assert
		assert.ErrorContains(t, err, "invalid character")
	})

	for _, tc := range []struct {
		name string
		use  string
	}{
		{name: "an excluded command", use: "upgrade"},
		{name: "shell completion", use: cobra.ShellCompRequestCmd},
	} {
		t.Run(tc.name+" skips the migration check", func(t *testing.T) {
			// Arrange
			home := filepath.Join(t.TempDir(), "home")
			stubToolHome(t, home)
			cmd := newContextCmd(t, tc.use)

			// Act
			err := persistentPreRunE(cmd, nil)

			// Assert
			require.NoError(t, err)
			assert.NoDirExists(t, home)
		})
	}
}

func Test_initCustomTools(t *testing.T) {
	// Arrange
	storeCustomTool(t, "claude")
	logs := iostreamstest.StubErr(t)

	// Act
	initCustomTools()

	// Assert
	assert.Equal(t, "agentic: warning: custom tools skipped: tool \"claude\" is built in and can't be redefined\n", logs.String())
}

func Test_restartAfterUpgrade(t *testing.T) {
	t.Run("not updated does nothing", func(t *testing.T) {
		// Act
		err := restartAfterUpgrade(false, nil)

		// Assert
		assert.NoError(t, err)
	})

	t.Run("failed upgrade returns its error", func(t *testing.T) {
		// Arrange
		upgradeErr := errors.New("update failed")

		// Act
		err := restartAfterUpgrade(false, upgradeErr)

		// Assert
		assert.ErrorIs(t, err, upgradeErr)
	})
}

func Test_inCommandChain(t *testing.T) {
	t.Run("matches command name", func(t *testing.T) {
		// Act
		result := inCommandChain(aliasesCmd, noUpdateCmds)

		// Assert
		assert.True(t, result)
	})

	t.Run("matches ancestor name for nested subcommand", func(t *testing.T) {
		// Arrange - `agentic completion zsh` reaches the update-check guard with
		// cmd.Name()=="zsh", which is not in noUpdateCmds; the ancestor walk must
		// find "completion" instead, since shells source this at startup.
		fakeRoot := &cobra.Command{Use: "agentic"}
		completionCmd := &cobra.Command{Use: "completion"}
		zshCmd := &cobra.Command{Use: "zsh"}
		fakeRoot.AddCommand(completionCmd)
		completionCmd.AddCommand(zshCmd)

		// Act
		result := inCommandChain(zshCmd, noUpdateCmds)

		// Assert
		assert.True(t, result)
	})

	t.Run("returns false when no ancestor matches", func(t *testing.T) {
		// Act
		result := inCommandChain(buildCmd, noUpdateCmds)

		// Assert
		assert.False(t, result)
	})
}

// TestHomeFlag checks --home stays one root flag that no command shadows with its own.
func TestHomeFlag(t *testing.T) {
	// Arrange
	var own []string
	var walk func(cmd *cobra.Command)
	walk = func(cmd *cobra.Command) {
		for _, sub := range cmd.Commands() {
			if sub.LocalNonPersistentFlags().Lookup("home") != nil || sub.PersistentFlags().Lookup("home") != nil {
				own = append(own, sub.CommandPath())
			}
			walk(sub)
		}
	}

	// Act
	walk(rootCmd)

	// Assert
	require.NotNil(t, rootCmd.PersistentFlags().Lookup("home"))
	assert.Empty(t, own)
}

// TestCommandArgs checks that Cobra validates the args of every command.
func TestCommandArgs(t *testing.T) {
	// Arrange
	var missing []string
	var walk func(cmd *cobra.Command)
	walk = func(cmd *cobra.Command) {
		for _, sub := range cmd.Commands() {
			// Cobra's own commands
			if sub.Name() == "help" || sub.Name() == "completion" {
				continue
			}

			if sub.Args == nil {
				missing = append(missing, sub.CommandPath()+": Args")
			}
			if sub.HasSubCommands() && sub.RunE == nil {
				missing = append(missing, sub.CommandPath()+": RunE")
			}
			walk(sub)
		}
	}

	// Act
	walk(rootCmd)

	// Assert
	assert.Empty(t, missing)
}

func TestUnknownArgs(t *testing.T) {
	for _, cmd := range []*cobra.Command{
		aliasesCmd,
		statusCmd,
		versionCmd,
		aquaCmd,
		imageCmd,
		marketplaceCmd,
		namespaceCmd,
		proxyCmd,
		secretCmd,
		volumeCmd,
	} {
		t.Run(cmd.Name(), func(t *testing.T) {
			// Arrange
			want := fmt.Sprintf(`unknown command "foo" for "agentic %s"`, cmd.Name())

			// Act
			err := cmd.ValidateArgs([]string{"foo"})

			// Assert
			assert.EqualError(t, err, want)
		})
	}
}

func Test_failUnknownHelpTopic(t *testing.T) {
	newRoot := func() *cobra.Command {
		root := &cobra.Command{Use: "app", SilenceErrors: true, SilenceUsage: true}
		root.AddCommand(&cobra.Command{Use: "sub", Short: "a subcommand", Run: func(*cobra.Command, []string) {}})
		root.SetOut(iostreams.Default().Out)
		root.SetErr(iostreams.Default().Err)
		failUnknownHelpTopic(root)
		return root
	}

	t.Run("unknown topic fails without output", func(t *testing.T) {
		// Arrange
		out := iostreamstest.StubCombined(t)
		root := newRoot()
		root.SetArgs([]string{"help", "nosuch"})

		// Act
		err := root.Execute()

		// Assert
		require.EqualError(t, err, `unknown help topic "nosuch"`)
		assert.Empty(t, out.String())
	})

	t.Run("known topic prints its help", func(t *testing.T) {
		// Arrange
		out := iostreamstest.StubOut(t)
		root := newRoot()
		root.SetArgs([]string{"help", "sub"})

		// Act
		err := root.Execute()

		// Assert
		require.NoError(t, err)
		assert.Contains(t, out.String(), "a subcommand")
	})
}

// newContextCmd returns a subcommand named use that has the root's --docker-context flag.
func newContextCmd(t *testing.T, use string) *cobra.Command {
	t.Helper()
	restoreDockerContext(t)
	cmd := &cobra.Command{Use: use}
	cmd.Flags().String("docker-context", "", "")
	(&cobra.Command{Use: "agentic"}).AddCommand(cmd)
	return cmd
}
