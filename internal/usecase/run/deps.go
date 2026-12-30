package run

import (
	"io"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/network/credentials"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// Docker is the subset of *docker.Client this package uses.
type Docker interface {
	InspectImage(name string) (*docker.ImageInfo, error)
	ListAllImages(filters ...docker.ImageFilter) ([]*docker.ImageInfo, error)
	EnsureNamedVolumes(rs sandbox.RunSpec, chownImage string) error
	SaveImage(image string, w io.Writer) error
	ReadImageFile(image, path string) ([]byte, error)
	BuildDockerdImage(image string, parent *docker.ImageInfo) error
	DryRun(rs sandbox.RunSpec, proxyLog string) error
	StartSidecars(rs sandbox.RunSpec, proxyLog string) (docker.Sidecars, error)
	RunTool(sidecars docker.Sidecars) error
	StopSidecars(sidecars docker.Sidecars)
	Teardown(toolHome string, id sandbox.RunID) error
	DryRunPublishedProxy(rs sandbox.RunSpec, proxyLog string, owner sandbox.Runtime) (docker.PublishedProxy, error)
	StartPublishedProxy(rs sandbox.RunSpec, proxyLog string, owner sandbox.Runtime) (docker.PublishedProxy, error)
	Capabilities() sandbox.Capabilities
	ServerVersion() (engine, version string, err error)
	CPUs() (int, error)
	RequireLocalContext(reason string) error
}

// Microsandbox is the subset of *microsandbox.Client this package uses.
type Microsandbox interface {
	Capabilities(agenticProxy bool) sandbox.Capabilities
	Available() error
	Version() (string, error)
	Ref(src microsandbox.ImageSource, image string) (ref string, found bool, err error)
	EnsureImage(src microsandbox.ImageSource, image string) (ref string, err error)
	EnsureDisks(rs sandbox.RunSpec) error
	Run(rs sandbox.RunSpec) error
	RunThroughProxy(rs sandbox.RunSpec, route microsandbox.ProxyRoute) error
	DryRun(rs sandbox.RunSpec) error
	DryRunThroughProxy(rs sandbox.RunSpec, route microsandbox.ProxyRoute) error
	Teardown(id sandbox.RunID) error
}

// ToolUpdate names the tool image a run offers an update for, and where its check state and config live.
type ToolUpdate struct {
	Home string
	RC   *agenticrc.Config
	// Layers are RC's files, approved before an accepted update builds
	Layers []agenticrc.Layer
	Tool   string
	Image  string
	// Registry is the base image prefix
	Registry string
}

// ToolUpdates offers a due tool update through prompter and applies it when accepted.
type ToolUpdates interface {
	Offer(u ToolUpdate, prompter Prompter) error
}

// SidecarImages builds the proxy and dind sidecar images a run needs when they're missing.
type SidecarImages interface {
	Ensure(proxy, dind bool, registry string) error
}

// CommandLog records the docker and msb commands a run runs, to the file it opened.
type CommandLog interface {
	Open(path string) error
	Close() error
}

// Watchdog tears a run down once this process exits.
type Watchdog interface {
	Spawn(run sandbox.RunRef) error
}

// Prompter approves what a run needs and offers tool updates.
type Prompter interface {
	agentichome.Approver
	OfferToolUpdate(tool, installed, latest string) bool
}

// Deps are what a Service runs with.
type Deps struct {
	Docker        Docker
	Microsandbox  Microsandbox
	Tools         *tools.Registry
	ToolUpdates   ToolUpdates
	SidecarImages SidecarImages
	Watchdog      Watchdog
	CommandLog    CommandLog
	Secrets       credentials.Store
}
