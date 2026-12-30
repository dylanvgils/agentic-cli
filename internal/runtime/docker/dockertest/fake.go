// Package dockertest has a fake of *docker.Client for the tests of the packages that use it.
package dockertest

import (
	"fmt"
	"io"
	"slices"

	"github.com/dylanvgils/agentic-cli/internal/image/sidecars"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/infra/redact"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// Fake has a func field per *docker.Client method; a nil field succeeds with a zero value or the default its method
// names.
type Fake struct {
	// ContextName is what Context returns
	ContextName string
	// AquaTokens records each RunAqua call's token
	AquaTokens []redact.String

	CurrentContextFn        func() (string, error)
	CheckDaemonFn           func() error
	BuildToolFn             func(tools.Tool, string, toolimage.BuildOptions) error
	BuildProxyImageFn       func(string, string, string, sidecars.BuildOptions) error
	BuildDindImageFn        func(string, sidecars.BuildOptions) error
	BuildAquaImageFn        func(sidecars.BuildOptions) error
	BuildDockerdImageFn     func(string, *docker.ImageInfo) error
	PullBaseFn              func(string, string) (bool, error)
	PullImageFn             func(string) error
	InspectImageFn          func(string) (*docker.ImageInfo, error)
	ListAllImagesFn         func(...docker.ImageFilter) ([]*docker.ImageInfo, error)
	SaveImageFn             func(string, io.Writer) error
	ReadImageFileFn         func(string, string) ([]byte, error)
	CleanImageFn            func(string) error
	CleanBaseImagesFn       func() error
	PruneImagesFn           func() (string, error)
	PruneBuildCacheFn       func() (string, error)
	DryRunFn                func(sandbox.RunSpec, string) error
	DryRunPublishedProxyFn  func(sandbox.RunSpec, string, sandbox.Runtime) (docker.PublishedProxy, error)
	StartPublishedProxyFn   func(sandbox.RunSpec, string, sandbox.Runtime) (docker.PublishedProxy, error)
	StartSidecarsFn         func(sandbox.RunSpec, string) (docker.Sidecars, error)
	RunToolFn               func(docker.Sidecars) error
	StopSidecarsFn          func(docker.Sidecars)
	SweepRunsFn             func(string) (docker.SweptRuns, error)
	TeardownFn              func(string, sandbox.RunID) error
	ListRunningContainersFn func() ([]*docker.ContainerInfo, error)
	RemoveNetworkFn         func() error
	EnsureNamedVolumesFn    func(sandbox.RunSpec, string) error
	CreateVolumeFn          func(name, chownImage string, owner platform.User) error
	ListVolumeNamesFn       func() ([]string, error)
	RemoveVolumeFn          func(string) error
	ListContextsFn          func() ([]string, error)
	RequireLocalContextFn   func(string) error
	VersionFn               func() (string, error)
	ServerVersionFn         func() (string, string, error)
	CPUsFn                  func() (int, error)
	CapabilitiesFn          func() sandbox.Capabilities

	// RunAqua answers through these by command: the update script, aqua list or aqua generate --detail
	AquaUpdateFn   func(config string) (string, error)
	AquaListFn     func(config string) (string, error)
	AquaDescribeFn func(config string, packages []string) (string, error)
}

// Context returns ContextName.
func (f *Fake) Context() string {
	return f.ContextName
}

// UseContext sets ContextName.
func (f *Fake) UseContext(name string) {
	f.ContextName = name
}

// CurrentContext returns ContextName unless stubbed.
func (f *Fake) CurrentContext() (string, error) {
	if f.CurrentContextFn == nil {
		return f.ContextName, nil
	}
	return f.CurrentContextFn()
}

func (f *Fake) CheckDaemon() error {
	if f.CheckDaemonFn == nil {
		return nil
	}
	return f.CheckDaemonFn()
}

func (f *Fake) BuildTool(t tools.Tool, image string, opts toolimage.BuildOptions) error {
	if f.BuildToolFn == nil {
		return nil
	}
	return f.BuildToolFn(t, image, opts)
}

func (f *Fake) PullBase(image, base string) (bool, error) {
	if f.PullBaseFn == nil {
		return false, nil
	}

	return f.PullBaseFn(image, base)
}

func (f *Fake) PullImage(image string) error {
	if f.PullImageFn == nil {
		return nil
	}

	return f.PullImageFn(image)
}

func (f *Fake) BuildProxyImage(image, version, sourceDir string, opts sidecars.BuildOptions) error {
	if f.BuildProxyImageFn == nil {
		return nil
	}
	return f.BuildProxyImageFn(image, version, sourceDir, opts)
}

func (f *Fake) BuildDindImage(image string, opts sidecars.BuildOptions) error {
	if f.BuildDindImageFn == nil {
		return nil
	}
	return f.BuildDindImageFn(image, opts)
}

func (f *Fake) BuildAquaImage(opts sidecars.BuildOptions) error {
	if f.BuildAquaImageFn == nil {
		return nil
	}
	return f.BuildAquaImageFn(opts)
}

func (f *Fake) BuildDockerdImage(image string, parent *docker.ImageInfo) error {
	if f.BuildDockerdImageFn == nil {
		return nil
	}
	return f.BuildDockerdImageFn(image, parent)
}

func (f *Fake) InspectImage(name string) (*docker.ImageInfo, error) {
	if f.InspectImageFn == nil {
		return nil, nil
	}
	return f.InspectImageFn(name)
}

// ImageID returns the ID InspectImage reports.
func (f *Fake) ImageID(image string) (id string, found bool, err error) {
	info, err := f.InspectImage(image)
	if err != nil || info == nil {
		return "", false, err
	}
	return info.ID, true, nil
}

func (f *Fake) ListAllImages(filters ...docker.ImageFilter) ([]*docker.ImageInfo, error) {
	if f.ListAllImagesFn == nil {
		return nil, nil
	}
	return f.ListAllImagesFn(filters...)
}

func (f *Fake) SaveImage(image string, w io.Writer) error {
	if f.SaveImageFn == nil {
		return nil
	}
	return f.SaveImageFn(image, w)
}

// ReadImageFile returns test roots unless stubbed.
func (f *Fake) ReadImageFile(image, path string) ([]byte, error) {
	if f.ReadImageFileFn == nil {
		return []byte("test-roots"), nil
	}
	return f.ReadImageFileFn(image, path)
}

func (f *Fake) CleanImage(image string) error {
	if f.CleanImageFn == nil {
		return nil
	}
	return f.CleanImageFn(image)
}

func (f *Fake) CleanBaseImages() error {
	if f.CleanBaseImagesFn == nil {
		return nil
	}
	return f.CleanBaseImagesFn()
}

func (f *Fake) PruneImages() (string, error) {
	if f.PruneImagesFn == nil {
		return "", nil
	}
	return f.PruneImagesFn()
}

func (f *Fake) PruneBuildCache() (string, error) {
	if f.PruneBuildCacheFn == nil {
		return "", nil
	}
	return f.PruneBuildCacheFn()
}

func (f *Fake) DryRun(rs sandbox.RunSpec, proxyLog string) error {
	if f.DryRunFn == nil {
		return nil
	}
	return f.DryRunFn(rs, proxyLog)
}

func (f *Fake) DryRunPublishedProxy(rs sandbox.RunSpec, proxyLog string, owner sandbox.Runtime) (docker.PublishedProxy, error) {
	if f.DryRunPublishedProxyFn == nil {
		return docker.PublishedProxy{}, nil
	}
	return f.DryRunPublishedProxyFn(rs, proxyLog, owner)
}

func (f *Fake) StartPublishedProxy(rs sandbox.RunSpec, proxyLog string, owner sandbox.Runtime) (docker.PublishedProxy, error) {
	if f.StartPublishedProxyFn == nil {
		return docker.PublishedProxy{}, nil
	}
	return f.StartPublishedProxyFn(rs, proxyLog, owner)
}

func (f *Fake) StartSidecars(rs sandbox.RunSpec, proxyLog string) (docker.Sidecars, error) {
	if f.StartSidecarsFn == nil {
		return docker.Sidecars{}, nil
	}
	return f.StartSidecarsFn(rs, proxyLog)
}

func (f *Fake) RunTool(sidecars docker.Sidecars) error {
	if f.RunToolFn == nil {
		return nil
	}
	return f.RunToolFn(sidecars)
}

func (f *Fake) StopSidecars(sidecars docker.Sidecars) {
	if f.StopSidecarsFn == nil {
		return
	}
	f.StopSidecarsFn(sidecars)
}

func (f *Fake) SweepRuns(toolHome string) (docker.SweptRuns, error) {
	if f.SweepRunsFn == nil {
		return docker.SweptRuns{}, nil
	}
	return f.SweepRunsFn(toolHome)
}

func (f *Fake) Teardown(toolHome string, id sandbox.RunID) error {
	if f.TeardownFn == nil {
		return nil
	}
	return f.TeardownFn(toolHome, id)
}

func (f *Fake) ListRunningContainers() ([]*docker.ContainerInfo, error) {
	if f.ListRunningContainersFn == nil {
		return nil, nil
	}
	return f.ListRunningContainersFn()
}

func (f *Fake) RemoveNetwork() error {
	if f.RemoveNetworkFn == nil {
		return nil
	}
	return f.RemoveNetworkFn()
}

func (f *Fake) EnsureNamedVolumes(rs sandbox.RunSpec, chownImage string) error {
	if f.EnsureNamedVolumesFn == nil {
		return nil
	}
	return f.EnsureNamedVolumesFn(rs, chownImage)
}

func (f *Fake) CreateVolume(name, chownImage string, owner platform.User) error {
	if f.CreateVolumeFn == nil {
		return nil
	}
	return f.CreateVolumeFn(name, chownImage, owner)
}

func (f *Fake) ListVolumeNames() ([]string, error) {
	if f.ListVolumeNamesFn == nil {
		return nil, nil
	}
	return f.ListVolumeNamesFn()
}

func (f *Fake) RemoveVolume(name string) error {
	if f.RemoveVolumeFn == nil {
		return nil
	}
	return f.RemoveVolumeFn(name)
}

func (f *Fake) ListContexts() ([]string, error) {
	if f.ListContextsFn == nil {
		return nil, nil
	}
	return f.ListContextsFn()
}

func (f *Fake) RequireLocalContext(reason string) error {
	if f.RequireLocalContextFn == nil {
		return nil
	}
	return f.RequireLocalContextFn(reason)
}

func (f *Fake) Version() (string, error) {
	if f.VersionFn == nil {
		return "", nil
	}
	return f.VersionFn()
}

func (f *Fake) CPUs() (int, error) {
	if f.CPUsFn == nil {
		return 0, nil
	}
	return f.CPUsFn()
}

// ServerVersion reports a recent Docker Engine unless stubbed.
func (f *Fake) ServerVersion() (string, string, error) {
	if f.ServerVersionFn == nil {
		return "Engine", "29.0.0", nil
	}
	return f.ServerVersionFn()
}

// Capabilities returns Docker's real capabilities unless stubbed.
func (f *Fake) Capabilities() sandbox.Capabilities {
	if f.CapabilitiesFn == nil {
		return (&docker.Client{}).Capabilities()
	}
	return f.CapabilitiesFn()
}

// RunAqua records token and answers through the field for command; any other command fails.
func (f *Fake) RunAqua(token redact.String, config string, command ...string) (string, error) {
	f.AquaTokens = append(f.AquaTokens, token)
	switch {
	case slices.Equal(command, []string{sidecars.AquaUpdate}):
		return callOrZero(f.AquaUpdateFn, config)
	case slices.Equal(command, []string{sidecars.AquaRun, "list"}):
		return callOrZero(f.AquaListFn, config)
	case len(command) > 3 && slices.Equal(command[:3], []string{sidecars.AquaRun, "generate", "--detail"}):
		if f.AquaDescribeFn == nil {
			return "", nil
		}
		return f.AquaDescribeFn(config, command[3:])
	}
	return "", fmt.Errorf("fake: unexpected aqua command %q", command)
}

// InspectReturns returns an InspectImageFn that always yields info and err.
func InspectReturns(info *docker.ImageInfo, err error) func(string) (*docker.ImageInfo, error) {
	return func(string) (*docker.ImageInfo, error) {
		return info, err
	}
}

// callOrZero calls fn with config, or returns nothing when it's nil.
func callOrZero(fn func(string) (string, error), config string) (string, error) {
	if fn == nil {
		return "", nil
	}
	return fn(config)
}
