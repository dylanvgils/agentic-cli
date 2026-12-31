package cli

import (
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/image/sidecars"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/usecase/aqua"
	"github.com/spf13/cobra"
)

var aquaCmd = &cobra.Command{
	Use:   "aqua",
	Short: "Manage the aqua packages pinned in .agenticrc.toml",
	Args:  cobra.NoArgs,
	RunE:  showHelp,
}

var aquaSearchCmd = &cobra.Command{
	Use:   "search <term>",
	Short: "Search the aqua registry for packages",
	Long: "List the aqua registry packages whose <owner>/<name> contains term, ignoring case. Up to 10 matches show their\n" +
		"latest version and description, ready to add to [build] aqua_packages. aqua runs in a throwaway container and\n" +
		"needs access to GitHub; to avoid rate limits, store a token with agentic secret set github-public or set GITHUB_TOKEN.",
	Example: `  agentic aqua search helm
  agentic aqua search golangci-lint`,
	Args: cobra.ExactArgs(1),
	RunE: runAquaSearch,
}

var aquaUpdateCmd = &cobra.Command{
	Use:   "update [package...]",
	Short: "Bump pinned aqua packages to their latest versions",
	Long: "Bump each [build] aqua_packages entry to its latest version in its own .agenticrc.toml, after confirmation.\n" +
		"aqua needs GitHub; to avoid rate limits, store a token with agentic secret set github-public or set GITHUB_TOKEN. Run agentic\n" +
		"build afterwards.",
	Example: `  agentic aqua update
  agentic aqua update helm/helm
  agentic aqua update --dry-run
  agentic aqua update --yes`,
	Args: cobra.ArbitraryArgs,
	RunE: runAquaUpdate,
}

// aquaSearchRow is one registry package in the search table.
type aquaSearchRow struct {
	entry       string `table:"PACKAGE"`
	description string `table:"DESCRIPTION"`
}

// aquaRow is one aqua package in the update table.
type aquaRow struct {
	pkg     string `table:"PACKAGE"`
	current string `table:"CURRENT"`
	latest  string `table:"LATEST"`
}

func init() {
	rootCmd.AddCommand(aquaCmd)
	aquaCmd.AddCommand(aquaSearchCmd, aquaUpdateCmd)

	addRegistryFlag(aquaSearchCmd)

	addYesFlag(aquaUpdateCmd, "write the updates without asking")
	addDryRunFlag(aquaUpdateCmd, "only show the available updates")
	addRegistryFlag(aquaUpdateCmd)
}

func runAquaSearch(cmd *cobra.Command, args []string) error {
	registry, err := collectRegistry(cmd)
	if err != nil {
		return err
	}

	svc := aqua.New(dockerClient, githubToken)
	result, err := svc.Search(args[0], registry)
	if err != nil {
		return err
	}

	switch {
	case len(result.Packages) == 0:
		logging.Infof("no aqua packages match %q", args[0])
		return nil
	case !result.Detailed:
		printAquaNames(result.Packages)
		return nil
	default:
		return writeTable(iostreams.Default().Out, aquaSearchRows(result.Packages))
	}
}

func runAquaUpdate(cmd *cobra.Command, args []string) error {
	project, err := currentProject(cmd)
	if err != nil {
		return err
	}

	registry, err := collectRegistry(cmd)
	if err != nil {
		return err
	}

	logging.Info("checking aqua packages for updates")
	service := aqua.New(dockerClient, githubToken)
	plan, err := service.Resolve(project, args, registry)
	if err != nil {
		return err
	}

	if err := printAquaPlan(plan); err != nil {
		return err
	}
	if !plan.Changed() {
		return nil
	}

	ok, err := confirmAquaUpdate(cmd)
	if err != nil || !ok {
		return err
	}

	return applyAquaPlan(service, plan)
}

// applyAquaPlan writes plan's updates and says how to install them.
func applyAquaPlan(service *aqua.Service, plan aqua.Plan) error {
	updated, err := service.Apply(plan)
	if updated > 0 {
		logging.Info("updated - run: agentic build <tool> to install the new versions (agentic update keeps the image's packages)")
	}
	return err
}

// confirmAquaUpdate reports whether to write the updates: never on --dry-run, else once confirmed.
func confirmAquaUpdate(cmd *cobra.Command) (bool, error) {
	dryRun, _ := cmd.Flags().GetBool(dryRunFlagName)
	if dryRun {
		return false, nil
	}

	prompter := newConfirmPrompter(cmd)
	return prompter.ConfirmAquaUpdate()
}

// printAquaNames prints the match count, then one package name per line.
func printAquaNames(packages []sidecars.AquaPackage) {
	logging.Infof("%d matches - narrow the search to see versions", len(packages))
	logging.Blank()
	for _, pkg := range packages {
		iostreams.Println(pkg.Name)
	}
}

// aquaSearchRows returns a table row per package, pinned as <owner>/<name>@<version> when the version is known.
func aquaSearchRows(packages []sidecars.AquaPackage) []aquaSearchRow {
	rows := make([]aquaSearchRow, 0, len(packages))
	for _, pkg := range packages {
		entry := pkg.Name
		if pkg.Version != "" {
			entry += "@" + pkg.Version
		}
		rows = append(rows, aquaSearchRow{
			entry:       entry,
			description: pkg.Description,
		})
	}
	return rows
}

// printAquaPlan prints aqua's warnings and a table per file, or that nothing changes.
func printAquaPlan(plan aqua.Plan) error {
	for _, warning := range plan.Warnings {
		logging.Warn(warning)
	}

	if len(plan.Files) == 0 {
		logging.Info("no aqua packages to check")
		return nil
	}

	for _, file := range plan.Files {
		if err := printAquaFile(file); err != nil {
			return err
		}
	}
	logging.Blank()

	if !plan.Changed() {
		logging.Info("every aqua package is at its latest version")
	}
	return nil
}

// printAquaFile prints file's path as a step and its table under it, updates marked ~ and the rest dimmed.
func printAquaFile(file aqua.FileBumps) error {
	table, err := aquaTable(file.Bumps)
	if err != nil {
		return err
	}

	logging.Blank()
	logging.Step(file.Path)
	header, body, _ := strings.Cut(table, "\n")
	logging.Detail("  " + header)
	body = strings.TrimSuffix(body, "\n")
	for i, line := range strings.Split(body, "\n") {
		if file.Bumps[i].Changed() {
			logging.Detail("~ " + line)
		} else {
			logging.Dimmed("  " + line)
		}
	}
	return nil
}

// aquaTable renders bumps as a table, one row per bump in order.
func aquaTable(bumps []aqua.Bump) (string, error) {
	rows := make([]aquaRow, 0, len(bumps))
	for _, bump := range bumps {
		rows = append(rows, aquaRow{
			pkg:     bump.Package,
			current: bump.Current,
			latest:  bump.Latest,
		})
	}

	var table strings.Builder
	if err := writeTable(&table, rows); err != nil {
		return "", err
	}
	return table.String(), nil
}
