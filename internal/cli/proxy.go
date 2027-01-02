package cli

import (
	"github.com/dylanvgils/agentic-cli/internal/image/sidecars"
	"github.com/dylanvgils/agentic-cli/internal/infra/buildinfo"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/dylanvgils/agentic-cli/internal/usecase/run"
	"github.com/dylanvgils/agentic-cli/internal/usecase/sidecar"
	"github.com/spf13/cobra"
)

// proxyCmd groups commands for the egress proxy.
var proxyCmd = &cobra.Command{
	Use:   "proxy",
	Short: "Manage the egress proxy image and show what the proxy flagged",
	Args:  cobra.NoArgs,
	RunE:  showHelp,
}

var proxyBuildCmd = &cobra.Command{
	Use:   "build",
	Short: "Build the proxy image",
	Args:  cobra.NoArgs,
	RunE:  runProxyBuild,
}

var proxyUpdateCmd = &cobra.Command{
	Use:   "update",
	Short: "Force a fresh proxy image build",
	Args:  cobra.NoArgs,
	RunE:  runProxyUpdate,
}

var proxyCleanCmd = &cobra.Command{
	Use:   "clean",
	Short: "Remove the proxy image",
	Args:  cobra.NoArgs,
	RunE:  runProxyClean,
}

var proxyLogCmd = &cobra.Command{
	Use:               proxyLogCmdName + " [run-id]",
	Short:             "Show what the proxy flagged in a run, the latest by default",
	Args:              cobra.MaximumNArgs(1),
	ValidArgsFunction: cobra.NoFileCompletions,
	RunE:              runProxyLog,
}

func init() {
	rootCmd.AddCommand(proxyCmd)
	proxyCmd.AddCommand(proxyBuildCmd, proxyUpdateCmd, proxyCleanCmd, proxyLogCmd)

	proxyBuildCmd.Flags().Bool(noCacheFlagName, false, "disable Docker layer cache for a fully fresh build")

	addRegistryFlag(proxyBuildCmd)
	addRegistryFlag(proxyUpdateCmd)
	addDryRunFlag(proxyBuildCmd, "print the generated Dockerfile instead of building")
	addDryRunFlag(proxyUpdateCmd, "print the generated Dockerfile instead of building")
}

func runProxyBuild(cmd *cobra.Command, _ []string) error {
	noCache, _ := cmd.Flags().GetBool(noCacheFlagName)
	return runProxyBuildOrUpdate(cmd, noCache)
}

func runProxyUpdate(cmd *cobra.Command, _ []string) error {
	return runProxyBuildOrUpdate(cmd, true)
}

// runProxyBuildOrUpdate builds the proxy image; `update` always forces noCache so a stale cached layer can't mask a proxy source or base-image change.
func runProxyBuildOrUpdate(cmd *cobra.Command, noCache bool) error {
	registry, err := collectRegistry(cmd)
	if err != nil {
		return err
	}

	opts := sidecars.BuildOptions{
		NoCache:  noCache,
		Registry: registry,
	}

	if dryRun, _ := cmd.Flags().GetBool(dryRunFlagName); dryRun {
		printProxyDockerfile(opts.Registry)
		return nil
	}

	logging.Infof("building %s", sidecars.ProxyImage)
	return sidecar.New(dockerClient).BuildProxy(opts)
}

func runProxyClean(_ *cobra.Command, _ []string) error {
	logging.Infof("removing %s", sidecars.ProxyImage)

	svc := newCleanService()
	return svc.CleanProxy()
}

func runProxyLog(_ *cobra.Command, args []string) error {
	if len(args) > 0 {
		return reportRun(args[0])
	}

	return reportLatestRun()
}

// reportRun prints what the proxy flagged in run runID.
func reportRun(runID string) error {
	log, err := run.FindProxyLog(toolHome, runID)
	if err != nil {
		return err
	}

	return log.Report()
}

// reportLatestRun prints what the proxy flagged in the run that started last.
func reportLatestRun() error {
	log, found, err := run.LatestProxyLog(toolHome)
	if err != nil {
		return err
	}

	if !found {
		logging.Info("no run has a proxy log")
		return nil
	}

	return log.Report()
}

// printProxyDockerfile prints the proxy image's generated Dockerfile for --dry-run.
func printProxyDockerfile(registry string) {
	content := sidecars.GenerateProxyDockerfile(buildinfo.Version, registry)
	sandbox.PrintDryRunText(sidecars.ProxyImage+" Dockerfile", content)
}
