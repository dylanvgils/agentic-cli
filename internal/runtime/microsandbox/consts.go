package microsandbox

import "github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"

// Shared constants of the package.

const (
	// DockerDisk is the size of the private disk dockerd keeps its data on, removed with the VM.
	DockerDisk = "20G"

	// volumePrefix marks agentic's msb named volumes, since msb volumes have no labels.
	volumePrefix = "agentic-"

	// projectLabel marks agentic's VMs, so ListRunning can find them.
	projectLabel = sandbox.LabelProject + "=" + sandbox.LabelProjectVal

	// dryRunEnvConfPlaceholder stands in for the forwarded env file in dry-run output, as it isn't written.
	dryRunEnvConfPlaceholder = "<forwarded env file>"

	// dryRunSecretConfPlaceholder stands in for the unwritten secret file in dry-run output.
	dryRunSecretConfPlaceholder = "<secret file>"
)
