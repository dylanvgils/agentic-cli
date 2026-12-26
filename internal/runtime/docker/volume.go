package docker

import (
	"fmt"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// EnsureNamedVolumes creates each named Docker volume in rs's mounts, owned by rs's user.
func (c *Client) EnsureNamedVolumes(rs sandbox.RunSpec, chownImage string) error {
	if rs.User == nil {
		return errNoHostUser
	}

	for _, m := range rs.Mounts {
		if !m.Named {
			continue
		}

		if err := c.ensureVolume(m.Source, chownImage, *rs.User); err != nil {
			return err
		}
	}
	return nil
}

// CreateVolume creates volume name for owner, or gives an existing agentic one to owner.
func (c *Client) CreateVolume(name, chownImage string, owner platform.User) error {
	projectArgs := volumeProjectArgs(name)
	out, err := c.output(projectArgs...)
	if err == nil && strings.TrimSpace(out) != sandbox.LabelProjectVal {
		return fmt.Errorf("volume %s already exists and is not agentic-managed", name)
	}

	return c.createOwnedVolume(name, chownImage, owner)
}

// ListVolumeNames returns only the names of agentic-managed volumes (no header row).
func (c *Client) ListVolumeNames() ([]string, error) {
	out, err := c.run("volume", "ls", arg("quiet"), labelFilter(sandbox.LabelProject, sandbox.LabelProjectVal))
	if err != nil {
		return nil, err
	}
	return strings.Fields(out), nil
}

// RemoveVolume validates that the named volume is agentic-managed, then removes it.
func (c *Client) RemoveVolume(name string) error {
	projectArgs := volumeProjectArgs(name)
	out, err := c.output(projectArgs...)
	if err != nil || strings.TrimSpace(out) != sandbox.LabelProjectVal {
		return fmt.Errorf("'%s' is not an agentic-managed volume", name)
	}

	_, err = c.run("volume", "rm", name)
	return err
}

func (c *Client) ensureVolume(name, chownImage string, owner platform.User) error {
	if _, err := c.run("volume", "inspect", name); err == nil {
		return nil
	}

	return c.createOwnedVolume(name, chownImage, owner)
}

// createOwnedVolume creates the labeled volume name if missing, then gives it to owner.
func (c *Client) createOwnedVolume(name, chownImage string, owner platform.User) error {
	createArgs := volumeCreateArgs(name)
	if _, err := c.run(createArgs...); err != nil {
		return fmt.Errorf("create volume %s: %w", name, err)
	}

	chownArgs := volumeChownArgs(name, chownImage, owner)
	if _, err := c.run(chownArgs...); err != nil {
		return fmt.Errorf("chown volume %s: %w", name, err)
	}

	return nil
}

// volumeProjectArgs returns the `docker volume inspect` args printing name's project label.
func volumeProjectArgs(name string) []string {
	return []string{
		"volume",
		"inspect",
		arg("format", projectLabelFormat),
		name,
	}
}

// volumeCreateArgs returns the `docker volume create` args for name, labeled as agentic's.
func volumeCreateArgs(name string) []string {
	return []string{
		"volume",
		"create",
		label(sandbox.LabelProject, sandbox.LabelProjectVal),
		name,
	}
}

// volumeChownArgs returns the `docker run` args that give owner the volume name.
func volumeChownArgs(name, image string, owner platform.User) []string {
	root := platform.User{}
	args := hardenedRunArgs(root)
	return append(args,
		// Root can't change an owner without it
		arg("cap-add", "CHOWN"),
		arg("volume", name+":/vol"),
		image,
		"chown",
		owner.String(),
		"/vol",
	)
}

// volumeSpec renders m as a --volume value: source:target[:options], with ro last.
func volumeSpec(m sandbox.Mount) string {
	opts := m.Options
	if m.ReadOnly {
		opts = append(slices.Clone(opts), "ro")
	}

	spec := m.Source + ":" + m.Target
	if len(opts) > 0 {
		spec += ":" + strings.Join(opts, ",")
	}
	return spec
}
