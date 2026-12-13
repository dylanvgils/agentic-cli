package cli

import (
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/usecase/clean"
	"github.com/dylanvgils/agentic-cli/internal/usecase/toolruns"
	"github.com/spf13/cobra"
)

// dataFlagName is clean's flag that also removes the tools' data.
const dataFlagName = "data"

var cleanCmd = &cobra.Command{
	Use:   "clean <tool|--all>",
	Short: "Remove tool image(s), and with --data their data",
	Long: "Remove a tool's image in the active namespace. --all removes every agentic image in every namespace,\n" +
		"plus the shared base and sidecar images; with a tool, only that tool's image in every namespace.\n" +
		"--data also removes the tool's data (logins, sessions, settings) in $AGENTIC_HOME/tools, after confirmation;\n" +
		"it works for a tool agentic no longer knows too, such as a removed custom tool.",
	Example: `  agentic clean claude
  agentic clean --all
  agentic clean claude --all
  agentic clean claude --data
  agentic clean --all --data --force`,
	Args:              cobra.MatchAll(cobra.MaximumNArgs(1), requireArgOrAll("tool")),
	ValidArgsFunction: cleanToolNamesFunc,
	RunE:              runClean,
}

func init() {
	rootCmd.AddCommand(cleanCmd)

	cleanCmd.Flags().Bool(dataFlagName, false, "also remove the tools' data, such as logins and sessions")
	cleanCmd.Flags().Bool("force", false, "remove the data without asking")
	addNamespaceFlag(cleanCmd)
	addAllFlag(cleanCmd, "remove every image in every namespace and the shared images, or the tool's image in every namespace")
}

func runClean(cmd *cobra.Command, args []string) error {
	namespace, err := projectNamespace(cmd)
	if err != nil {
		return err
	}

	all, _ := cmd.Flags().GetBool(allFlagName)
	data, _ := cmd.Flags().GetBool(dataFlagName)
	force, _ := cmd.Flags().GetBool("force")
	scope := clean.Scope{
		Tool:      firstArg(args),
		Namespace: namespace,
		All:       all,
		Data:      data,
	}

	svc := newCleanService()
	plan, err := svc.Resolve(scope)
	if err != nil {
		return err
	}

	confirmed := len(plan.Data) == 0 || force || newTTYPrompter().ConfirmDataRemove(plan.Data)
	if !confirmed {
		return nil
	}

	logCleanSummary(plan)
	return svc.Apply(plan)
}

// newCleanService returns the clean service on Docker, plus microsandbox when it's installed.
func newCleanService() *clean.Service {
	// Only installed runtimes hold image copies
	var runtimes []clean.ImageCleaner
	if msbClient.Available() == nil {
		runtimes = append(runtimes, msbClient)
	}

	runs := toolruns.New(dockerClient, msbClient, toolRegistry)
	return clean.New(toolHome, dockerClient, toolRegistry, runs, runtimes...)
}

// cleanToolNamesFunc completes built tools and, with --data, the tools that have data.
func cleanToolNamesFunc(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	names, directive := builtToolNamesFunc(cmd, args, toComplete)
	data, _ := cmd.Flags().GetBool(dataFlagName)
	if len(args) > 0 || !data {
		return names, directive
	}

	svc := newCleanService()
	// A data dir that can't be listed just isn't suggested
	dataTools, _ := svc.DataTools()
	names = append(names, dataTools...)
	slices.Sort(names)
	return slices.Compact(names), directive
}

// logCleanSummary prints the summary line of images about to be removed, or nothing when there are none.
func logCleanSummary(plan clean.Plan) {
	if len(plan.Targets) == 0 {
		return
	}

	labels := make([]string, len(plan.Targets))
	for i, t := range plan.Targets {
		labels[i] = t.Label
	}
	logging.Infof("removing %d image(s): %s", len(labels), strings.Join(labels, ", "))
}
