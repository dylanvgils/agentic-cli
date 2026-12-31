package cli

import (
	"cmp"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
)

var statusCmd = &cobra.Command{
	Use:   statusCmdName,
	Short: "Show Docker and microsandbox status and how many agentic containers and VMs are running",
	Args:  cobra.NoArgs,
	RunE:  runStatus,
}

// statusDetail is the status lines; a count that couldn't be read is left empty.
type statusDetail struct {
	docker        string `field:"Docker"`
	dockerContext string `field:"Docker context"`
	microsandbox  string `field:"Microsandbox"`
	containers    string `field:"Containers running"`
	vms           string `field:"VMs running"`
}

func init() {
	rootCmd.AddCommand(statusCmd)
}

func runStatus(cmd *cobra.Command, _ []string) error {
	if _, err := readConfig(cmd); err != nil {
		logging.Warnf("can't read the config: %v", err)
	}

	// A failed lookup shouldn't hide the rest of the status
	ctx, _ := dockerClient.CurrentContext()

	daemonErr := dockerClient.CheckDaemon()
	docker := "running"
	if daemonErr != nil {
		docker = "not running"
	}
	detail := statusDetail{
		docker:        docker,
		dockerContext: cmp.Or(ctx, "-"),
		microsandbox:  msbStatus(),
	}

	if daemonErr == nil {
		if containers, err := dockerClient.ListRunningContainers(); err != nil {
			logging.Warnf("list Docker containers: %v", err)
		} else {
			detail.containers = strconv.Itoa(len(containers))
		}
	}

	if msbClient.Available() == nil {
		if sandboxes, err := msbClient.ListRunning(); err != nil {
			logging.Warn(err.Error())
		} else {
			detail.vms = strconv.Itoa(len(sandboxes))
		}
	}

	return writeFields(iostreams.Default().Out, "", detail)
}

// msbStatus reports whether the optional msb binary is installed.
func msbStatus() string {
	if msbClient.Available() != nil {
		return "not installed"
	}
	return "installed"
}
