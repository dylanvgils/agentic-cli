package cli

import (
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/usecase/aqua"
	"github.com/spf13/cobra"
)

var aquaCmd = &cobra.Command{
	Use:   "aqua",
	Short: "Manage the aqua packages pinned in .agenticrc.toml",
	Args:  cobra.NoArgs,
}

var aquaSearchCmd = &cobra.Command{
	Use:   "search <term>",
	Short: "Search the aqua registry for packages",
	Long: "List the aqua registry packages whose <owner>/<name> contains term, ignoring case. Up to 10 matches show their\n" +
		"latest version and description, ready to add to [build] aqua_packages. aqua runs in a throwaway container and\n" +
		"needs access to GitHub; set GITHUB_TOKEN to avoid rate limits.",
	Example: `  agentic aqua search helm
  agentic aqua search golangci-lint`,
	Args: cobra.ExactArgs(1),
	RunE: runAquaSearch,
}

var aquaUpdateCmd = &cobra.Command{
	Use:   "update [package...]",
	Short: "Bump pinned aqua packages to their latest versions",
	Long: "Look up the latest version of each [build] aqua_packages entry in the .agenticrc.toml files that apply to the\n" +
		"current directory, show them per file and, after confirmation, write each bump back into the file it came from.\n" +
		"aqua runs in a throwaway container and needs access to GitHub; set GITHUB_TOKEN to avoid rate limits.\n" +
		"Run agentic build afterwards to install the new versions.",
	Example: `  agentic aqua update
  agentic aqua update helm/helm
  agentic aqua update --dry-run
  GITHUB_TOKEN=$(gh auth token) agentic aqua update --yes`,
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

	aquaUpdateCmd.Flags().Bool("yes", false, "write the updates without asking")

	addDryRunFlag(aquaUpdateCmd, "only show the available updates")
	addRegistryFlag(aquaUpdateCmd)
}

func runAquaSearch(cmd *cobra.Command, args []string) error {
	result, err := aqua.New(dockerClient).Search(args[0], collectRegistry(cmd))
	if err != nil {
		return err
	}

	if len(result.Packages) == 0 {
		logging.Infof("no aqua packages match %q", args[0])
		return nil
	}

	if !result.Detailed {
		logging.Infof("%d matches - narrow the search to see versions", len(result.Packages))
		logging.Blank()
		for _, pkg := range result.Packages {
			iostreams.Println(pkg.Name)
		}
		return nil
	}

	rows := make([]aquaSearchRow, 0, len(result.Packages))
	for _, pkg := range result.Packages {
		entry := pkg.Name
		if pkg.Version != "" {
			entry += "@" + pkg.Version
		}
		rows = append(rows, aquaSearchRow{entry: entry, description: pkg.Description})
	}
	return writeTable(iostreams.Default().Out, rows)
}

func runAquaUpdate(cmd *cobra.Command, args []string) error {
	project, err := currentProject(cmd)
	if err != nil {
		return err
	}

	logging.Info("checking aqua packages for updates")
	service := aqua.New(dockerClient)
	plan, err := service.Resolve(project, args, collectRegistry(cmd))
	if err != nil {
		return err
	}

	if err := printAquaPlan(plan); err != nil {
		return err
	}

	if !plan.Changed() {
		return nil
	}

	dryRun, _ := cmd.Flags().GetBool(dryRunFlagName)
	yes, _ := cmd.Flags().GetBool("yes")
	if dryRun {
		return nil
	}
	if !yes && !newTTYPrompter().ConfirmAquaUpdate() {
		return nil
	}

	if err := service.Apply(plan); err != nil {
		return err
	}

	logging.Info("updated - run: agentic build <tool> to install the new versions (agentic update keeps the image's packages)")
	return nil
}

// printAquaPlan warns about aqua's warnings and prints a table per file, or that there's nothing to update.
func printAquaPlan(plan aqua.Plan) error {
	for _, warning := range plan.Warnings {
		logging.Warn(warning)
	}

	if len(plan.Files) == 0 {
		logging.Info("no aqua packages to check")
		return nil
	}

	for _, file := range plan.Files {
		rows := make([]aquaRow, 0, len(file.Bumps))
		for _, bump := range file.Bumps {
			rows = append(rows, aquaRow{pkg: bump.Package, current: bump.Current, latest: bump.Latest})
		}
		iostreams.Println(file.Path)
		if err := writeTable(iostreams.Default().Out, rows); err != nil {
			return err
		}
		iostreams.Println()
	}

	if !plan.Changed() {
		logging.Info("every aqua package is at its latest version")
	}
	return nil
}
