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

// EnsureDisks creates the missing disks of rs's mounts and refuses one another VM uses.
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
		exists := slices.Contains(existing, disk)
		if err := c.ensureDisk(rs, disk, exists); err != nil {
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

// ensureDisk creates disk, or checks that no other VM uses it if it exists.
func (c *Client) ensureDisk(rs sandbox.RunSpec, disk string, exists bool) error {
	if exists {
		return c.checkDiskFree(disk)
	}
	return c.createDisk(rs, disk)
}

// checkDiskFree refuses disk while a running VM mounts it, clearer than msb's own error.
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

// createDisk creates and sets up disk, removing it again if its setup fails.
func (c *Client) createDisk(rs sandbox.RunSpec, disk string) error {
	// Fails on a parallel run's disk, so only an own disk is ever removed
	createArgs := diskCreateArgs(disk)
	if _, err := c.runner.Run(createArgs...); err != nil {
		return fmt.Errorf("create msb disk %s: %w", disk, err)
	}

	setupArgs := diskSetupArgs(rs, disk)
	if _, err := c.runner.Run(setupArgs...); err != nil {
		setupErr := fmt.Errorf("set up msb disk %s: %w", disk, err)
		removeErr := c.RemoveVolume(disk)
		return errors.Join(setupErr, removeErr)
	}
	return nil
}

// diskVolumes returns the disk of each Disk mount in mounts, without the volume prefix.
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

// diskSetupArgs returns the args of the VM that empties disk and gives it to the host user.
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
