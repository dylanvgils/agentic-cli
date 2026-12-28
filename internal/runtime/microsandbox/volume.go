package microsandbox

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// diskSetupDir is where the setup VM mounts a new disk.
const diskSetupDir = "/vol"

// EnsureDisks creates rs's missing disks and refuses one in use.
func (c *Client) EnsureDisks(rs sandbox.RunSpec) error {
	disks := diskVolumes(rs.Mounts)
	if len(disks) == 0 {
		return nil
	}

	existing, err := c.ListVolumeNames()
	if err != nil {
		return err
	}

	for _, disk := range disks {
		if err := c.ensureDisk(rs, disk, existing); err != nil {
			return err
		}
	}

	return nil
}

// ListVolumeNames lists agentic's msb named volumes, without their prefix.
func (c *Client) ListVolumeNames() ([]string, error) {
	out, err := c.runner.Run("volume", "ls", arg("quiet"))
	if err != nil {
		return nil, fmt.Errorf("list msb volumes: %w", err)
	}

	var names []string
	for line := range strings.Lines(out) {
		line = strings.TrimSpace(line)
		if name, ok := strings.CutPrefix(line, volumePrefix); ok && name != "" {
			names = append(names, name)
		}
	}

	return names, nil
}

// RemoveVolume removes agentic's msb named volume name.
func (c *Client) RemoveVolume(name string) error {
	if _, err := c.runner.Run("volume", "rm", volumePrefix+name); err != nil {
		return fmt.Errorf("remove msb volume %s: %w", name, err)
	}

	return nil
}

// ensureDisk creates disk unless existing has it, recreating one whose setup was interrupted.
func (c *Client) ensureDisk(rs sandbox.RunSpec, disk string, existing []string) error {
	exists := slices.Contains(existing, disk)
	pending := slices.Contains(existing, disk+diskPendingSuffix)

	switch {
	case exists && pending:
		return c.recreateDisk(rs, disk)
	case exists:
		return c.checkDiskFree(disk)
	case pending:
		return c.createDisk(rs, disk)
	default:
		return c.createNewDisk(rs, disk)
	}
}

// recreateDisk replaces a disk whose setup was interrupted, unless it's in use.
func (c *Client) recreateDisk(rs sandbox.RunSpec, disk string) error {
	if err := c.checkDiskFree(disk); err != nil {
		return err
	}

	if err := c.RemoveVolume(disk); err != nil {
		return err
	}

	return c.createDisk(rs, disk)
}

// createNewDisk marks disk as pending, then creates it.
func (c *Client) createNewDisk(rs sandbox.RunSpec, disk string) error {
	if err := c.markDiskPending(disk); err != nil {
		return err
	}

	return c.createDisk(rs, disk)
}

// checkDiskFree refuses a disk that a running VM mounts.
func (c *Client) checkDiskFree(disk string) error {
	vms, err := c.listVMs(diskLabel(disk))
	if err != nil {
		return fmt.Errorf("list the VMs using msb disk %s: %w", disk, err)
	}

	if len(vms) > 0 {
		return fmt.Errorf("disk %s is in use by another run; wait until it ends, "+
			`or set sandbox_dirs_storage = "directory" to run in parallel`, disk)
	}

	return nil
}

// markDiskPending creates the volume that marks disk as not set up yet.
func (c *Client) markDiskPending(disk string) error {
	if _, err := c.runner.Run("volume", "create", arg("quiet"), volumePrefix+disk+diskPendingSuffix); err != nil {
		return fmt.Errorf("mark msb disk %s as pending: %w", disk, err)
	}

	return nil
}

// createDisk creates and sets up a disk marked as pending, then removes the mark.
func (c *Client) createDisk(rs sandbox.RunSpec, disk string) error {
	pending := disk + diskPendingSuffix

	// Fails on a parallel run's disk, so only an own disk is ever removed
	createArgs := diskCreateArgs(disk)
	if _, err := c.runner.Run(createArgs...); err != nil {
		createErr := fmt.Errorf("create msb disk %s: %w", disk, err)
		// A mark left on a parallel run's disk would have the next run delete it
		removeErr := c.RemoveVolume(pending)
		return errors.Join(createErr, removeErr)
	}

	if err := c.setUpDisk(rs, disk); err != nil {
		return err
	}

	// The run must stop if this fails, as the next run would delete the disk
	return c.RemoveVolume(pending)
}

// setUpDisk gives disk to the host user, and removes it if that fails.
func (c *Client) setUpDisk(rs sandbox.RunSpec, disk string) error {
	setupArgs := diskSetupArgs(rs, disk)
	if _, err := c.runner.Run(setupArgs...); err != nil {
		setupErr := fmt.Errorf("set up msb disk %s: %w", disk, err)
		removeErr := c.RemoveVolume(disk)
		return errors.Join(setupErr, removeErr)
	}

	return nil
}

// diskVolumes returns the disk names of mounts, without the volume prefix.
func diskVolumes(mounts []sandbox.Mount) []string {
	var disks []string
	for _, m := range mounts {
		if m.Disk {
			disks = append(disks, diskVolumeName(m))
		}
	}

	return disks
}

// diskVolumeName names m's disk, without the volume prefix.
func diskVolumeName(m sandbox.Mount) string {
	return m.Source + diskSuffix
}

// diskLabel returns the label of the VMs that mount disk.
func diskLabel(disk string) string {
	return sandbox.LabelEntry(diskLabelPrefix+disk, "true")
}

// diskLabelArgs returns the label flags for the disks in mounts.
func diskLabelArgs(mounts []sandbox.Mount) []string {
	var args []string
	for _, disk := range diskVolumes(mounts) {
		args = append(args, arg("label", diskLabel(disk)))
	}

	return args
}

// diskMountArg returns the flag mounting disk at target; msb refuses an owner on a disk.
func diskMountArg(disk, target string) string {
	return arg("mount-named", volumePrefix+disk+":"+target+":kind=disk,size="+volumeDiskSize)
}

// diskCreateArgs returns the `msb volume create` args for disk.
func diskCreateArgs(disk string) []string {
	return []string{
		"volume",
		"create",
		arg("quiet"),
		arg("kind", "disk"),
		arg("size", volumeDiskSize),
		volumePrefix + disk,
	}
}

// diskSetupArgs returns the args of the VM that empties and chowns disk.
func diskSetupArgs(rs sandbox.RunSpec, disk string) []string {
	root := platform.User{}
	owner := platform.HostUser()
	script := fmt.Sprintf("rm -rf %[1]s/lost+found && chown %[2]s %[1]s", diskSetupDir, owner)

	return []string{
		"run",
		arg("quiet"),
		arg("label", projectLabel),
		arg("label", runLabel(rs.RunID)),
		arg("label", diskLabel(disk)),
		arg("user", root.String()),
		arg("no-net"),
		arg("no-tty"),
		arg("no-stdin"),
		diskMountArg(disk, diskSetupDir),
		arg("entrypoint", "/bin/sh"),
		rs.Image,
		"--",
		"-c",
		script,
	}
}
