package cli

import (
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/usecase/preload"
	"github.com/dylanvgils/agentic-cli/internal/usecase/update"
	"github.com/spf13/cobra"
)

var updateCmd = &cobra.Command{
	Use:   "update <tool|--all>",
	Short: "Update tool image(s) to latest version",
	Long: "Update tool image(s) to latest version. Checks the latest version available\n" +
		"upstream first and rebuilds the tool step without cache if it's newer, so the\n" +
		"installer fetches the latest version. Also rebuilds on a new base image, checked\n" +
		"at most once every 24h per image (--pull=false to skip, --pull to check now).\n" +
		"Reinstalls old apt packages, and skips the build when nothing changed\n" +
		"(--no-cache to force it).\n" +
		"--all updates every agentic image in every namespace.",
	Example: `  agentic update claude
  agentic update --all
  agentic update claude --all
  agentic update claude --base java
  agentic update claude --base java,dotnet
  agentic update claude --base-exact node
  agentic update claude --apt-exact make,gcc
  agentic update claude --no-cache
  agentic update claude --pull=false`,
	Args: cobra.MatchAll(
		cobra.MaximumNArgs(1),
		knownToolArg,
		requireArgOrAll("tool"),
	),
	ValidArgsFunction: toolNamesFunc,
	RunE:              runUpdate,
}

func init() {
	rootCmd.AddCommand(updateCmd)

	updateCmd.Flags().Bool(noCacheFlagName, false, "also rebuild base layers (fully fresh build)")
	updateCmd.Flags().Bool(pullFlagName, true, "pull the latest base images, at most once every 24h per image (--pull=false to skip, e.g. offline; --pull to force a check now)")

	addBuildFlags(updateCmd)
	addDryRunFlag(updateCmd, "print the generated Dockerfile instead of building")
	addNamespaceFlag(updateCmd)
	addAllFlag(updateCmd, "update every image in every namespace, or the tool's image in every namespace")
}

func runUpdate(cmd *cobra.Command, args []string) error {
	project, err := currentProject(cmd)
	if err != nil {
		return err
	}

	flags := buildInput(cmd)
	warnSkipInstallChecksum(flags)

	all, _ := cmd.Flags().GetBool(allFlagName)
	scope := update.Scope{
		Tool:          firstArg(args),
		NamespaceFlag: namespaceFlag(cmd),
		All:           all,
	}

	preloader := preload.New(dockerClient, msbClient, toolHome)
	svc := update.New(dockerClient, upstreamClient, preloader, toolRegistry, layerSet, toolHome)
	baseSet, aptSet := buildFlagsSet(cmd)
	req := update.Request{
		Scope:        scope,
		Flags:        flags,
		BaseSet:      baseSet,
		AptSet:       aptSet,
		PullExplicit: cmd.Flags().Changed(pullFlagName),
		Project:      project,
	}
	plan, err := svc.Resolve(req, newTTYPrompter())
	if err != nil {
		return err
	}

	// Only --all can match nothing; a named tool always resolves to its image
	if len(plan.Targets) == 0 {
		if !plan.Skipped {
			logging.Info("no agentic images found; run 'agentic build' first")
		}
		return nil
	}

	if dryRun, _ := cmd.Flags().GetBool(dryRunFlagName); dryRun {
		return svc.DryRun(plan)
	}

	logUpdateSummary(plan)
	return svc.Apply(plan)
}

// buildFlagsSet reports whether a --base(-exact) and an --apt(-exact) flag was given; see tools.UpdateOptionsFor.
func buildFlagsSet(cmd *cobra.Command) (baseSet, aptSet bool) {
	flags := cmd.Flags()
	baseSet = flags.Changed("base") || flags.Changed(baseExactFlagName)
	aptSet = flags.Changed("apt") || flags.Changed(aptExactFlagName)
	return baseSet, aptSet
}

// logUpdateSummary prints the summary line of images to update.
func logUpdateSummary(plan update.Plan) {
	images := make([]string, len(plan.Targets))
	for i, t := range plan.Targets {
		images[i] = t.Image
	}

	logging.Infof("updating %d image(s): %s", len(images), strings.Join(images, ", "))
}
