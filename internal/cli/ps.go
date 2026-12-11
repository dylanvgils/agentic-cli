package cli

import (
	"github.com/spf13/cobra"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/dylanvgils/agentic-cli/internal/usecase/toolruns"
)

var psCmd = &cobra.Command{
	Use:   "ps",
	Short: "List the running agentic containers and VMs in the active or specified namespace",
	Args:  cobra.NoArgs,
	RunE:  runPs,
}

// psRow is one ps table row.
type psRow struct {
	tool      string          `table:"TOOL"`
	namespace string          `table:"NAMESPACE"`
	runtime   sandbox.Runtime `table:"RUNTIME"`
	image     string          `table:"IMAGE"`
	status    string          `table:"STATUS"`
	ports     string          `table:"PORTS"`
	name      string          `table:"NAME"`
}

func init() {
	rootCmd.AddCommand(psCmd)

	addNamespaceFlag(psCmd)
	addAllFlag(psCmd, allNamespacesUsage)
}

func runPs(cmd *cobra.Command, _ []string) error {
	namespace, err := listedNamespace(cmd)
	if err != nil {
		return err
	}

	svc := toolruns.New(dockerClient, msbClient, toolRegistry)
	runs := svc.List(namespace)
	return writeRuns(namespace, runs)
}

// writeRuns prints runs, one row each; namespace is the one listed, or empty for every namespace.
func writeRuns(namespace string, runs []toolruns.Run) error {
	if len(runs) == 0 {
		logNoneFound("running containers or VMs", namespace)
		return nil
	}

	rows := make([]psRow, len(runs))
	for i, r := range runs {
		rows[i] = psRow{
			tool:      r.Tool,
			namespace: r.Namespace,
			runtime:   r.Runtime,
			image:     r.Image,
			status:    r.Status,
			ports:     r.Ports,
			name:      r.Name,
		}
	}
	return writeTable(iostreams.Default().Out, rows)
}
