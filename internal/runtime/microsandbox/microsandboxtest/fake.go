// Package microsandboxtest has a fake of *microsandbox.Client for the tests of the packages that use it.
package microsandboxtest

import (
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// Fake has a func field per *microsandbox.Client method; a nil field succeeds with a zero value or the default its
// method names.
type Fake struct {
	AvailableFn          func() error
	VersionFn            func() (string, error)
	RefFn                func(microsandbox.ImageSource, string) (string, bool, error)
	EnsureImageFn        func(microsandbox.ImageSource, string) (string, error)
	EnsureDisksFn        func(sandbox.RunSpec) error
	CleanImageFn         func(string) error
	ListRunningFn        func() ([]*microsandbox.Sandbox, error)
	PortsFn              func(string) ([]microsandbox.PublishedPort, error)
	RunFn                func(sandbox.RunSpec) error
	RunThroughProxyFn    func(sandbox.RunSpec, microsandbox.ProxyRoute) error
	DryRunFn             func(sandbox.RunSpec) error
	DryRunThroughProxyFn func(sandbox.RunSpec, microsandbox.ProxyRoute) error
	TeardownFn           func(sandbox.RunID) error
	ListVolumeNamesFn    func() ([]string, error)
	RemoveVolumeFn       func(string) error
	CapabilitiesFn       func(bool) sandbox.Capabilities
}

func (f *Fake) Available() error {
	if f.AvailableFn == nil {
		return nil
	}
	return f.AvailableFn()
}

// Version reports a recent msb unless stubbed.
func (f *Fake) Version() (string, error) {
	if f.VersionFn == nil {
		return "0.7.12", nil
	}
	return f.VersionFn()
}

// Ref reports image as its own ref unless stubbed.
func (f *Fake) Ref(src microsandbox.ImageSource, image string) (string, bool, error) {
	if f.RefFn == nil {
		return image, true, nil
	}
	return f.RefFn(src, image)
}

// EnsureImage reports image as its own ref unless stubbed.
func (f *Fake) EnsureImage(src microsandbox.ImageSource, image string) (string, error) {
	if f.EnsureImageFn == nil {
		return image, nil
	}
	return f.EnsureImageFn(src, image)
}

func (f *Fake) EnsureDisks(rs sandbox.RunSpec) error {
	if f.EnsureDisksFn == nil {
		return nil
	}
	return f.EnsureDisksFn(rs)
}

func (f *Fake) CleanImage(image string) error {
	if f.CleanImageFn == nil {
		return nil
	}
	return f.CleanImageFn(image)
}

func (f *Fake) ListRunning() ([]*microsandbox.Sandbox, error) {
	if f.ListRunningFn == nil {
		return nil, nil
	}
	return f.ListRunningFn()
}

func (f *Fake) Ports(name string) ([]microsandbox.PublishedPort, error) {
	if f.PortsFn == nil {
		return nil, nil
	}
	return f.PortsFn(name)
}

func (f *Fake) Run(rs sandbox.RunSpec) error {
	if f.RunFn == nil {
		return nil
	}
	return f.RunFn(rs)
}

func (f *Fake) RunThroughProxy(rs sandbox.RunSpec, route microsandbox.ProxyRoute) error {
	if f.RunThroughProxyFn == nil {
		return nil
	}
	return f.RunThroughProxyFn(rs, route)
}

func (f *Fake) DryRun(rs sandbox.RunSpec) error {
	if f.DryRunFn == nil {
		return nil
	}
	return f.DryRunFn(rs)
}

func (f *Fake) DryRunThroughProxy(rs sandbox.RunSpec, route microsandbox.ProxyRoute) error {
	if f.DryRunThroughProxyFn == nil {
		return nil
	}
	return f.DryRunThroughProxyFn(rs, route)
}

func (f *Fake) Teardown(id sandbox.RunID) error {
	if f.TeardownFn == nil {
		return nil
	}
	return f.TeardownFn(id)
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

// Capabilities returns msb's real capabilities unless stubbed.
func (f *Fake) Capabilities(agenticProxy bool) sandbox.Capabilities {
	if f.CapabilitiesFn == nil {
		return (&microsandbox.Client{}).Capabilities(agenticProxy)
	}
	return f.CapabilitiesFn(agenticProxy)
}
