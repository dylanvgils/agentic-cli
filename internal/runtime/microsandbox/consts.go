package microsandbox

import "github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"

// Shared constants of the package.

const (
	// DockerDisk is the size of the private disk dockerd keeps its data on, removed with the VM.
	DockerDisk = "20G"

	// volumePrefix marks agentic's msb named volumes, since msb volumes have no labels.
	volumePrefix = "agentic-"

	// volumeDiskSize is a volume disk's size; msb refuses another for an existing disk.
	volumeDiskSize = "20G"

	// diskSuffix keeps a volume's disk apart from a directory volume of the same name.
	diskSuffix = "-disk"

	// diskPendingSuffix names the empty volume that marks a disk whose setup isn't done.
	diskPendingSuffix = "-setup"

	// diskLabelPrefix starts the label of the VMs that mount a disk.
	diskLabelPrefix = "agentic.disk."

	// projectLabel marks agentic's VMs, so ListRunning can find them.
	projectLabel = sandbox.LabelProject + "=" + sandbox.LabelProjectVal

	// dryRunEnvConfPlaceholder stands in for the forwarded env file in dry-run output, as it isn't written.
	dryRunEnvConfPlaceholder = "<forwarded env file>"

	// dryRunSecretConfPlaceholder stands in for the unwritten secret file in dry-run output.
	dryRunSecretConfPlaceholder = "<secret file>"
)
