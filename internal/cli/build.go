package cli

import (
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/usecase/build"
	"github.com/dylanvgils/agentic-cli/internal/usecase/preload"
	"github.com/spf13/cobra"
)

var buildCmd = &cobra.Command{
	Use:   "build <tool|--all>",
	Short: "Build tool image(s)",
	Long:  "Build a tool image, or every tool's image with --all.",
	Example: `  agentic build claude
  agentic build --all
  agentic build claude --base node
  agentic build claude --base node,java
  agentic build claude --base node --node 22
  agentic build claude --base java --java 17
  agentic build claude --base-exact node
  agentic build claude --apt-exact make,gcc
  agentic build claude --cache-from type=registry,ref=registry.example.com/cache`,
	Args: cobra.MatchAll(
		cobra.MaximumNArgs(1),
		knownToolArg,
		requireArgOrAll("tool"),
		argOrAllExclusive,
	),
	ValidArgsFunction: buildToolNamesFunc,
	RunE:              runBuild,
}

func init() {
	rootCmd.AddCommand(buildCmd)

	buildCmd.Flags().Bool(noCacheFlagName, false, "disable Docker layer cache for a fully fresh build")
	buildCmd.Flags().Bool(pullFlagName, false, "pull the latest base images from the registry before building")
	buildCmd.Flags().StringArray("cache-from", nil, "external build cache to import, passed to docker build --cache-from (e.g. type=registry,ref=registry.example.com/cache); repeatable")
	buildCmd.Flags().StringArray("cache-to", nil, "external build cache to export, passed to docker build --cache-to (e.g. type=registry,ref=registry.example.com/cache,mode=max); repeatable")

	addBuildFlags(buildCmd)
	addDryRunFlag(buildCmd, "print the generated Dockerfile instead of building")
	addNamespaceFlag(buildCmd)
	addAllFlag(buildCmd, "build every tool")
}

func runBuild(cmd *cobra.Command, args []string) error {
	project, err := currentProject(cmd)
	if err != nil {
		return err
	}

	flags := buildInput(cmd)
	dryRun, _ := cmd.Flags().GetBool(dryRunFlagName)
	names := args
	all, _ := cmd.Flags().GetBool(allFlagName)
	if all {
		names = allToolNames(project.Config)
	}

	warnSkipInstallChecksum(flags)

	preloader := preload.New(dockerClient, msbClient, toolHome)
	svc := build.New(dockerClient, preloader, toolRegistry, layerSet, toolHome)
	req := build.Request{
		Names:         names,
		All:           all,
		NamespaceFlag: namespaceFlag(cmd),
		Flags:         flags,
		Project:       project,
	}
	plan, err := svc.Resolve(req, newTTYPrompter())
	if err != nil {
		return err
	}

	if dryRun {
		return svc.DryRun(plan)
	}

	logBuildSummary(plan)
	return svc.Apply(plan)
}

// logBuildSummary prints the summary line of the images about to be built.
func logBuildSummary(plan build.Plan) {
	images := make([]string, len(plan.Targets))
	for i, t := range plan.Targets {
		images[i] = t.Image
	}
	logging.Infof("building %d image(s): %s", len(images), strings.Join(images, ", "))
}

// allToolNames returns the sorted names of the known tools and rc's.
func allToolNames(rc *agenticrc.Config) []string {
	names := toolRegistry.Names()
	for _, t := range rc.Tools {
		names = append(names, t.Name)
	}
	slices.Sort(names)
	return slices.Compact(names)
}
