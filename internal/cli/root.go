// Package cli provides the Agentic CLI
package cli

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/infra/buildinfo"
	"github.com/dylanvgils/agentic-cli/internal/infra/git"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/infra/secretstore"
	"github.com/dylanvgils/agentic-cli/internal/infra/selfupdate"
	"github.com/dylanvgils/agentic-cli/internal/usecase/migrate"
	"github.com/dylanvgils/agentic-cli/internal/usecase/upgradecheck"
	"github.com/spf13/cobra"
)

var (
	// toolHome is the agentic data directory, from the root --home flag.
	toolHome string

	// completionCmds are Cobra's hidden commands behind shell tab completion, which must stay quiet and fast.
	completionCmds = []string{cobra.ShellCompRequestCmd, cobra.ShellCompNoDescRequestCmd}

	// noDockerCmds lists subcommands that do not require a running Docker daemon.
	noDockerCmds = append([]string{"completion", "help", "aliases", "config", "version", "upgrade", statusCmdName, proxyLogCmdName, "marketplace", "marketplaces", "instructions", "migrate", "secret", "secrets"}, completionCmds...)
	// showDockerCmds lists the noDockerCmds that show Docker data.
	showDockerCmds = []string{"aliases", "instructions", statusCmdName}
	// noUpdateCmds lists subcommands that skip the automatic update check.
	noUpdateCmds = append([]string{"completion", "aliases", "upgrade"}, completionCmds...)
	// noMigrateCmds lists subcommands that skip the automatic migration check.
	noMigrateCmds = append([]string{"completion", "aliases", "upgrade", "migrate"}, completionCmds...)
)

var rootCmd = &cobra.Command{
	Use:   "agentic",
	Short: "Run AI coding agents in a container or microVM",
	Long: `Agentic runs AI coding agents in a sandbox on your machine: a hardened Docker
container, or a microVM with its own kernel (--runtime microsandbox).`,
	Version:           buildinfo.Version,
	SilenceUsage:      true,
	SilenceErrors:     true,
	RunE:              showHelp,
	PersistentPreRunE: persistentPreRunE,
}

func init() {
	cobra.OnInitialize(initCustomTools)

	rootCmd.PersistentFlags().StringVar(&toolHome, homeFlagName, defaultToolHome(),
		"agentic data directory (overrides $AGENTIC_HOME)")
	rootCmd.PersistentFlags().String(dockerContextFlagName, "",
		"Docker context to use (overrides .agenticrc.toml and agentic.json)")
	_ = rootCmd.RegisterFlagCompletionFunc(dockerContextFlagName, dockerContextsFunc)
}

// initCustomTools adds the stored custom tools before args are checked, warning about skipped ones.
func initCustomTools() {
	if err := addCustomTools(); err != nil {
		logging.Warnf("custom tools skipped: %v", err)
	}
}

// Execute runs the CLI on iostreams.Default and prints a returned error once.
func Execute() {
	rootCmd.SetOut(iostreams.Default().Out)
	rootCmd.SetErr(iostreams.Default().Err)
	failUnknownHelpTopic(rootCmd)

	if err := rootCmd.Execute(); err != nil {
		logging.Error(err.Error())
		os.Exit(1)
	}
}

// persistentPreRunE prepares and checks what a command needs, and offers an upgrade.
func persistentPreRunE(cmd *cobra.Command, args []string) error {
	// A bare command group only shows its help
	if cmd.HasParent() && cmd.HasSubCommands() {
		return nil
	}

	withProject(cmd)

	// Before the context, as approving one saves to the agentic home
	if cmd.Parent() != nil && !inCommandChain(cmd, noMigrateCmds) {
		if _, err := migrate.Run(toolHome); err != nil {
			return err
		}

		if err := agentichome.CreateConfig(toolHome); err != nil {
			logging.Warnf("could not create agentic.json: %v", err)
		}
	}

	if err := resolveContext(cmd); err != nil {
		return err
	}

	secretStore = secretstore.New(toolHome)

	if err := checkDocker(cmd, args); err != nil {
		return err
	}

	if err := checkGit(cmd, args); err != nil {
		return err
	}

	if cmd.Parent() != nil && !inCommandChain(cmd, noUpdateCmds) {
		checker := upgradecheck.New(releasesClient)
		updated, err := checker.Check(toolHome, newTTYPrompter())
		return restartAfterUpgrade(updated, err)
	}

	return nil
}

// resolveContext resolves the active Docker context from --docker-context, .agenticrc.toml, or agentic.json and points dockerClient at it; if none are set, the docker CLI's own context resolution applies.
func resolveContext(cmd *cobra.Command) error {
	dockerContext, _ := cmd.Flags().GetString(dockerContextFlagName)
	if dockerContext == "" {
		configured, err := configuredContext(cmd)
		if err != nil {
			return err
		}

		dockerContext = configured
	}

	dockerClient.UseContext(dockerContext)

	return nil
}

// configuredContext returns the config's context; only a Docker command asks or fails.
func configuredContext(cmd *cobra.Command) (string, error) {
	if needsDocker(cmd) {
		if _, err := readConfig(cmd); err != nil {
			return "", err
		}

		return approvedContext(cmd, newTTYPrompter())
	}

	// Without a terminal it refuses instead of asking
	configured, err := approvedContext(cmd, ttyPrompter{})
	if err == nil {
		return configured, nil
	}

	if inCommandChain(cmd, showDockerCmds) {
		logging.Warn("the Docker context may not be the project's, run `agentic ps` to see why")
	}

	machineWide, _ := precedence.DockerContext(nil, toolHome)
	return machineWide, nil
}

// approvedContext returns the config's Docker context once approver approved it.
func approvedContext(cmd *cobra.Command, approver agentichome.Approver) (string, error) {
	project, err := currentProject(cmd)
	if err != nil {
		return "", err
	}

	approved, err := agentichome.CheckContextTrust(project, toolHome, flagTrustDir, approver)
	if err != nil {
		return "", err
	}

	return precedence.DockerContext(approved.Config(), toolHome)
}

// readConfig returns cmd's project, or an error if it or the agentic home can't be read.
func readConfig(cmd *cobra.Command) (agenticrc.Project, error) {
	project, err := currentProject(cmd)
	if err != nil {
		return agenticrc.Project{}, err
	}

	if _, err := agentichome.LoadConfig(toolHome); err != nil {
		return agenticrc.Project{}, err
	}

	if _, err := agentichome.LoadState(toolHome); err != nil {
		return agenticrc.Project{}, err
	}

	return project, nil
}

// checkDocker verifies the Docker daemon is reachable before any subcommand that needs it runs.
func checkDocker(cmd *cobra.Command, _ []string) error {
	if !needsDocker(cmd) {
		return nil
	}

	return dockerClient.CheckDaemon()
}

// needsDocker reports whether cmd uses Docker; bare `agentic` only shows help.
func needsDocker(cmd *cobra.Command) bool {
	return cmd.HasParent() && !inCommandChain(cmd, noDockerCmds)
}

// checkGit verifies git is on the host PATH before `run` starts a tool that needs it to sync configured marketplaces.
func checkGit(cmd *cobra.Command, args []string) error {
	if cmd.Name() != "run" || len(args) == 0 {
		return nil
	}

	toolConfig, ok := toolRegistry.Builtin(args[0])
	if !ok {
		return nil
	}

	project, err := currentProject(cmd)
	if err != nil {
		return nil
	}

	// Only decides whether git is needed; the run reads the approved config
	if !newRunService().ToolNeedsMarketplaceSync(toolConfig, project.Config, toolHome) {
		return nil
	}

	return git.CheckAvailable()
}

// restartAfterUpgrade reruns the command on the new binary after an upgrade; returns err if the upgrade failed.
func restartAfterUpgrade(updated bool, err error) error {
	if err != nil {
		return err
	}
	if !updated {
		return nil
	}

	if err := selfupdate.Restart(); err != nil {
		return fmt.Errorf("updated, but rerunning the command failed - run it again: %w", err)
	}
	return nil
}

// defaultToolHome returns $AGENTIC_HOME, else the platform's default agentic home.
func defaultToolHome() string {
	if env := os.Getenv(agentichome.Env); env != "" {
		return env
	}
	return platform.ToolHomeDefault()
}

// inCommandChain reports whether cmd or any ancestor up to (not including) root has a name in names (e.g. matches "completion" for `completion bash`).
func inCommandChain(cmd *cobra.Command, names []string) bool {
	for command := cmd; command.Parent() != nil; command = command.Parent() {
		if slices.Contains(names, command.Name()) {
			return true
		}
	}
	return false
}

// showHelp is the RunE of a command that only groups subcommands.
func showHelp(cmd *cobra.Command, _ []string) error {
	return cmd.Help()
}

// failUnknownHelpTopic makes `help <unknown>` fail like an unknown command instead of printing usage.
func failUnknownHelpTopic(root *cobra.Command) {
	root.InitDefaultHelpCmd()
	help, _, err := root.Find([]string{"help"})
	if err != nil || help == root {
		return
	}

	run := help.Run
	help.Run = nil
	help.RunE = func(c *cobra.Command, args []string) error {
		if cmd, _, err := c.Root().Find(args); cmd == nil || err != nil {
			return fmt.Errorf("unknown help topic %q", strings.Join(args, " "))
		}
		run(c, args)
		return nil
	}
}
