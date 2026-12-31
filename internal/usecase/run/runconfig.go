package run

import (
	"path"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/network/credentials"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// Target identifies the tool and image a RunSpec is being built for.
type Target struct {
	ToolName       string
	ImageName      string
	SkipEntrypoint bool
	// ToolArgs are the command line's args after the tool name
	ToolArgs []string
}

// runConfig is a run resolved against its config, before it creates anything.
type runConfig struct {
	Target Target
	Tool   tools.Tool
	RC     *agenticrc.Config
	Image  *docker.ImageInfo // the tool image, nil when it isn't built

	Runtime runtimeConfig
	Homes   homes
	Egress  egressConfig
	Limits  sandbox.ResourceLimits // the tool's, resolved against the config
	Dind    sandbox.DindSpec       // Limits resolved against the tool's

	Mounts       runMounts
	Marketplaces []precedence.Marketplace // the tool's, from agentic.json and the config
	Env          []string                 // from the config and the flags
	ToolArgs     []string                 // from the config and the command line
	Ports        []sandbox.PortMapping

	Registry string
	DryRun   bool
}

// runtimeConfig is where the run executes and what that runtime offers.
type runtimeConfig struct {
	Name sandbox.Runtime // empty means Docker
	Caps sandbox.Capabilities
}

// homes are the tool home on the host and the home inside the container.
type homes struct {
	Tool      string
	Container string
}

// runMounts are the mounts a run adds to the tool's own.
type runMounts struct {
	Base        []sandbox.Mount // the tool's own, the flags' and the config's
	SandboxDirs []sandbox.Mount // the volumes for sandbox_dirs
}

// egressConfig is how the run's egress is controlled.
type egressConfig struct {
	Mode         sandbox.EgressMode
	Rules        []sandbox.AllowRule
	Integrations []string
	Credentials  []credentials.Resolved // empty in a preview
}

// runFiles are the files a run creates in its temp dir, as mount specs, and its proxy CA.
type runFiles struct {
	Instructions string           // the instructions snapshot, empty when disabled
	CABundle     string           // the system CA bundle with CA, empty without one
	CA           *sandbox.ProxyCA // set when the proxy decrypts
}

// ephemeralDirs returns the tool's dirs and npm's cache, minus those a mount replaces.
func (c runConfig) ephemeralDirs() []sandbox.EphemeralDir {
	dirs := slices.Clone(c.Tool.Runtime.EphemeralDirs)
	npmCache := tools.NpmCacheDir()
	if c.hasNode() && !slices.Contains(dirs, npmCache) && !c.isInMount(npmCache) {
		dirs = append(dirs, npmCache)
	}
	return slices.DeleteFunc(dirs, c.isMounted)
}

// hasNode reports whether the tool image has Node.js.
func (c runConfig) hasNode() bool {
	return c.Image != nil && c.Image.HasLayer(layers.NodeName)
}

// isMounted reports whether one of the run's own mounts is at dir.
func (c runConfig) isMounted(dir sandbox.EphemeralDir) bool {
	target := sandbox.ExpandTmpfsSpec(dir.Path, c.Homes.Container)
	return hasTarget(c.Mounts.Base, target)
}

// isInMount reports whether dir is below one of the run's own mounts.
func (c runConfig) isInMount(dir sandbox.EphemeralDir) bool {
	target := sandbox.ExpandTmpfsSpec(dir.Path, c.Homes.Container)
	return slices.ContainsFunc(c.Mounts.Base, func(m sandbox.Mount) bool {
		return strings.HasPrefix(target, path.Clean(m.Target)+"/")
	})
}
