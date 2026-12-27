package cli

import (
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/usecase/clean"
	"github.com/dylanvgils/agentic-cli/internal/usecase/toolruns"
	"github.com/spf13/cobra"
)

var pruneCmd = &cobra.Command{
	Use:   "prune",
	Short: "Free disk space without removing tool images",
	Long: "Remove leftover sidecars and run networks, dangling agentic images, custom installs and tool definitions " +
		"no image was built with and, after confirmation, Docker's unused build cache. " +
		"With --logs, also remove every run's logs regardless of age. " +
		"The build cache can't be limited to agentic's builds, so it includes your other builds too.",
	Args: cobra.NoArgs,
	RunE: runPrune,
}

func init() {
	rootCmd.AddCommand(pruneCmd)

	pruneCmd.Flags().Bool("logs", false, "also remove every run's logs, regardless of age")
	addYesFlag(pruneCmd, "clear the build cache without asking")
}

func runPrune(cmd *cobra.Command, _ []string) error {
	logs, _ := cmd.Flags().GetBool("logs")
	prompter := newConfirmPrompter(cmd)

	logging.Info("pruning unused resources")
	runs := toolruns.New(dockerClient, msbClient)
	svc := clean.New(toolHome, dockerClient, toolRegistry, runs)
	return svc.Prune(logs, prompter.ConfirmCachePrune)
}
