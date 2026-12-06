package microsandbox

import (
	"errors"
	"fmt"

	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// Teardown stops run id's VMs; best-effort and idempotent. The run's env file goes with its temp dir.
func (c *Client) Teardown(id sandbox.RunID) error {
	if _, err := sandbox.ParseRunID(id.String()); err != nil {
		return err
	}
	return c.stopRunVMs(id)
}

// stopRunVMs stops the running VMs labelled with run id.
func (c *Client) stopRunVMs(id sandbox.RunID) error {
	vms, err := c.listVMs(runLabel(id))
	if err != nil {
		return fmt.Errorf("list the VMs of run %s: %w", id, err)
	}

	var errs []error
	for _, vm := range vms {
		if _, err := c.runner.Run("stop", vm.Name); err != nil {
			errs = append(errs, fmt.Errorf("stop VM %s: %w", vm.Name, err))
		}
	}
	return errors.Join(errs...)
}

// runLabel returns run id's VM label.
func runLabel(id sandbox.RunID) string {
	return sandbox.LabelEntry(sandbox.LabelRun, id.String())
}
