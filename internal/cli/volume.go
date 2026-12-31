package cli

import (
	"github.com/dylanvgils/agentic-cli/internal/image/buildsteps"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/dylanvgils/agentic-cli/internal/usecase/volumes"
	"github.com/spf13/cobra"
)

var volumeCmd = &cobra.Command{
	Use:   "volume",
	Short: "Manage named volumes",
	Long:  "Manage named volumes created by agentic, in Docker and microsandbox.",
	Args:  cobra.NoArgs,
	RunE:  showHelp,
}

var volumeCreateCmd = &cobra.Command{
	Use:   "create <name>",
	Short: "Create a named agentic-managed Docker volume",
	Args:  cobra.ExactArgs(1),
	RunE:  runVolumeCreate,
}

var volumeListCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls"},
	Short:   "List all agentic-managed volumes",
	Args:    cobra.NoArgs,
	RunE:    runVolumeList,
}

var volumeRemoveCmd = &cobra.Command{
	Use:               "remove <name|--all>",
	Aliases:           []string{"rm"},
	Short:             "Remove an agentic-managed volume, or all of them with --all",
	Args:              cobra.MatchAll(cobra.MaximumNArgs(1), requireArgOrAll("volume name"), argOrAllExclusive),
	RunE:              runVolumeRemove,
	ValidArgsFunction: volumeNamesFunc,
}

var volumesCmd = &cobra.Command{
	Use:   "volumes",
	Short: "List all agentic-managed volumes (shortcut for volume list)",
	Args:  cobra.NoArgs,
	RunE:  runVolumeList,
}

// volumeRow is one line of the volume list table.
type volumeRow struct {
	name    string          `table:"NAME"`
	runtime sandbox.Runtime `table:"RUNTIME"`
}

func init() {
	rootCmd.AddCommand(volumeCmd, volumesCmd)
	volumeCmd.AddCommand(volumeCreateCmd, volumeListCmd, volumeRemoveCmd)

	addYesFlag(volumeRemoveCmd, "with --all, remove the volumes without asking")
	addAllFlag(volumeRemoveCmd, "remove every agentic-managed volume")
}

func runVolumeCreate(cmd *cobra.Command, args []string) error {
	name := args[0]
	registry, err := collectRegistry(cmd)
	if err != nil {
		return err
	}

	busybox := buildsteps.BusyboxImageFor(registry)
	owner := platform.HostUser()

	if err := dockerClient.CreateVolume(name, busybox, owner); err != nil {
		return err
	}

	logging.Infof("created volume %s", name)
	return nil
}

func runVolumeList(_ *cobra.Command, _ []string) error {
	all, err := newVolumeService().List()
	if err != nil {
		return err
	}

	if len(all) == 0 {
		logging.Info("no agentic-managed volumes found")
		return nil
	}

	rows := make([]volumeRow, len(all))
	for i, v := range all {
		rows[i] = volumeRow{
			name:    v.Name,
			runtime: v.Runtime,
		}
	}
	return writeTable(iostreams.Default().Out, rows)
}

func runVolumeRemove(cmd *cobra.Command, args []string) error {
	svc := newVolumeService()
	if len(args) == 1 {
		if err := svc.RemoveNamed(args[0]); err != nil {
			return err
		}
		logging.Infof("removed volume %s", args[0])
		return nil
	}

	return removeAllVolumes(cmd, svc)
}

// newVolumeService returns a volumes Service over Docker and, when installed, microsandbox.
func newVolumeService() *volumes.Service {
	var others []volumes.Runtime
	if msbClient.Available() == nil {
		others = append(others, volumes.Runtime{Name: sandbox.RuntimeMicrosandbox, Store: msbClient})
	}
	return volumes.New(dockerClient, others...)
}

// removeAllVolumes lists every agentic-managed volume and removes them once the user confirms.
func removeAllVolumes(cmd *cobra.Command, svc *volumes.Service) error {
	all, err := svc.List()
	if err != nil {
		return err
	}
	if len(all) == 0 {
		logging.Info("no agentic-managed volumes found")
		return nil
	}

	labels := make([]string, len(all))
	for i, v := range all {
		labels[i] = v.Label()
	}
	prompter := newConfirmPrompter(cmd)
	ok, err := prompter.ConfirmVolumeRemove(labels)
	if err != nil || !ok {
		return err
	}

	logging.Infof("removing %d volume(s)", len(all))
	return svc.RemoveAll(all)
}
