package cli

import (
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/usecase/aquaupdate"
	"github.com/spf13/cobra"
)

var aquaCmd = &cobra.Command{
	Use:   "aqua",
	Short: "Manage the aqua packages pinned in .agenticrc.toml",
	Args:  cobra.NoArgs,
}

var aquaUpdateCmd = &cobra.Command{
	Use:   "update [package...]",
	Short: "Bump pinned aqua packages to their latest versions",
	Long: "Bump each [build] aqua_packages entry to its latest version in its own .agenticrc.toml, after confirmation.\n" +
		"aqua needs GitHub; set GITHUB_TOKEN to avoid rate limits. Run agentic build afterwards.",
	Example: `  agentic aqua update
  agentic aqua update helm/helm
  agentic aqua update --dry-run
  GITHUB_TOKEN=$(gh auth token) agentic aqua update --yes`,
	RunE: runAquaUpdate,
}

// aquaRow is one aqua package in the update table.
type aquaRow struct {
	pkg     string `table:"PACKAGE"`
	current string `table:"CURRENT"`
	latest  string `table:"LATEST"`
}

func init() {
	rootCmd.AddCommand(aquaCmd)
	aquaCmd.AddCommand(aquaUpdateCmd)

	aquaUpdateCmd.Flags().Bool("yes", false, "write the updates without asking")

	addDryRunFlag(aquaUpdateCmd, "only show the available updates")
	addRegistryFlag(aquaUpdateCmd)
}

func runAquaUpdate(cmd *cobra.Command, args []string) error {
	project, err := currentProject(cmd)
	if err != nil {
		return err
	}

	logging.Info("checking aqua packages for updates")
	service := aquaupdate.New(dockerClient)
	plan, err := service.Resolve(project, args, collectRegistry(cmd))
	if err != nil {
		return err
	}

	if err := printAquaPlan(plan); err != nil {
		return err
	}
	if !plan.Changed() || !confirmAquaUpdate(cmd) {
		return nil
	}

	if err := service.Apply(plan); err != nil {
		return err
	}
	logging.Info("updated - run: agentic build <tool> to install the new versions (agentic update keeps the image's packages)")
	return nil
}

// confirmAquaUpdate reports whether to write the updates: never on --dry-run, always on --yes, else asks.
func confirmAquaUpdate(cmd *cobra.Command) bool {
	dryRun, _ := cmd.Flags().GetBool(dryRunFlagName)
	if dryRun {
		return false
	}

	yes, _ := cmd.Flags().GetBool("yes")
	return yes || newTTYPrompter().ConfirmAquaUpdate()
}

// printAquaPlan prints aqua's warnings and a table per file, or that nothing changes.
func printAquaPlan(plan aquaupdate.Plan) error {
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
func printAquaFile(file aquaupdate.FileBumps) error {
	table, err := aquaTable(file.Bumps)
	if err != nil {
		return err
	}

	logging.Blank()
	logging.Step(file.Path)
	header, body, _ := strings.Cut(table, "\n")
	logging.Detail("  " + header)
	for i, line := range strings.Split(strings.TrimSuffix(body, "\n"), "\n") {
		if file.Bumps[i].Changed() {
			logging.Detail("~ " + line)
		} else {
			logging.Note("  " + line)
		}
	}
	return nil
}

// aquaTable renders bumps as a table, one row per bump in order.
func aquaTable(bumps []aquaupdate.Bump) (string, error) {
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
