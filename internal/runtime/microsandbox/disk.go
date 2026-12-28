package microsandbox

import (
	"fmt"
	"slices"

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

// ensureDisk creates disk unless existing has it, and finishes an interrupted setup.
func (c *Client) ensureDisk(rs sandbox.RunSpec, disk string, existing []string) error {
	pending := slices.Contains(existing, pendingMarkName(disk))
	if !slices.Contains(existing, disk) {
		return c.createDisk(rs, disk, pending)
	}

	if err := c.checkDiskFree(disk); err != nil {
		return err
	}

	if pending {
		return c.setUpDisk(rs, disk)
	}

	return nil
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

// createDisk creates disk, marked as pending until it's set up.
func (c *Client) createDisk(rs sandbox.RunSpec, disk string, marked bool) error {
	if !marked {
		mark := pendingMarkName(disk)
		if _, err := c.runner.Run("volume", "create", arg("quiet"), volumePrefix+mark); err != nil {
			return fmt.Errorf("mark msb disk %s as pending: %w", disk, err)
		}
	}

	createArgs := diskCreateArgs(disk)
	if _, err := c.runner.Run(createArgs...); err != nil {
		return fmt.Errorf("create msb disk %s: %w", disk, err)
	}

	return c.setUpDisk(rs, disk)
}

// setUpDisk gives disk to the host user and removes its mark; it can safely run again.
func (c *Client) setUpDisk(rs sandbox.RunSpec, disk string) error {
	setupArgs := diskSetupArgs(rs, disk)
	if _, err := c.runner.Run(setupArgs...); err != nil {
		return fmt.Errorf("set up msb disk %s: %w", disk, err)
	}

	mark := pendingMarkName(disk)
	return c.RemoveVolume(mark)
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

// pendingMarkName names the volume that marks disk as pending, without the volume prefix.
func pendingMarkName(disk string) string {
	return disk + diskPendingSuffix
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
