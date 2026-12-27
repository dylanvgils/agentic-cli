// Package toolruns reads what agentic's tools have on every runtime, without running anything: running tools and their images.
package toolruns

import (
	"fmt"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// Service lists the tools running in Docker containers and microsandbox VMs, and their images.
type Service struct {
	docker Docker
	msb    Microsandbox
}

// Run is a running tool, in a container or a VM.
type Run struct {
	Tool      string
	Namespace string
	Runtime   sandbox.Runtime
	Image     string
	Status    string
	Name      string
	// Ports are the forwarded ports like `docker ps` shows them, without the loopback address they all bind
	Ports string
}

// New returns a Service listing tools on Docker and microsandbox.
func New(d Docker, msb Microsandbox) *Service {
	return &Service{
		docker: d,
		msb:    msb,
	}
}

// List returns the tools running in namespace, or in every namespace when it is empty, leaving out sidecars; a runtime
// it can't list gets a warning.
func (s *Service) List(namespace string) []Run {
	dockerRuns := s.dockerRuns()
	msbRuns := s.msbRuns()
	runs := append(dockerRuns, msbRuns...)
	return slices.DeleteFunc(runs, func(r Run) bool {
		// Sidecars have no tool
		return r.Tool == "" || (namespace != "" && r.Namespace != namespace)
	})
}

// RunningTools returns the tools running in any namespace, or an error when it can't tell.
func (s *Service) RunningTools() (map[string]bool, error) {
	containers, err := s.docker.ListRunningContainers()
	if err != nil {
		return nil, err
	}
	vmTools, err := s.msbTools()
	if err != nil {
		return nil, err
	}

	running := make(map[string]bool)
	for _, c := range containers {
		running[c.Tool] = true
	}
	for _, tool := range vmTools {
		running[tool] = true
	}
	return running, nil
}

// RunningImages returns the images of running containers, sidecars included, and VMs, or an error when it can't tell.
func (s *Service) RunningImages() (map[string]bool, error) {
	containers, err := s.docker.ListRunningContainers()
	if err != nil {
		return nil, err
	}
	sandboxes, err := s.runningVMs()
	if err != nil {
		return nil, err
	}

	running := make(map[string]bool)
	for _, c := range containers {
		running[c.Image] = true
	}
	for _, sb := range sandboxes {
		running[sb.Image] = true
	}
	return running, nil
}

// Images returns the tool images in namespace, or in every namespace when it is empty, leaving out sidecar images.
func (s *Service) Images(namespace string) ([]*docker.ImageInfo, error) {
	var filters []docker.ImageFilter
	if namespace != "" {
		filters = append(filters, docker.NamespaceFilter(namespace))
	}

	images, err := s.docker.ListAllImages(filters...)
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(images, func(info *docker.ImageInfo) bool {
		return !info.IsToolImage()
	}), nil
}

// dockerRuns returns what runs in Docker containers, or nothing with a warning when Docker can't be listed.
func (s *Service) dockerRuns() []Run {
	if err := s.docker.CheckDaemon(); err != nil {
		logging.Warnf("skipping Docker: %v", err)
		return nil
	}
	containers, err := s.docker.ListRunningContainers()
	if err != nil {
		logging.Warnf("list Docker containers: %v", err)
		return nil
	}

	runs := make([]Run, len(containers))
	for i, c := range containers {
		ports := strings.Split(c.Ports, ", ")
		runs[i] = Run{
			Tool:      c.Tool,
			Namespace: c.Namespace,
			Runtime:   sandbox.RuntimeDocker,
			Image:     c.Image,
			Status:    c.Status,
			Name:      c.Name,
			Ports:     shownPorts(ports),
		}
	}
	return runs
}

// msbRuns returns what runs in microsandbox VMs, or nothing when msb isn't installed or, with a warning, can't list them; a
// VM whose ports can't be read is listed without them, with a warning.
func (s *Service) msbRuns() []Run {
	if s.msb.Available() != nil {
		return nil
	}
	sandboxes, err := s.msb.ListRunning()
	if err != nil {
		logging.Warn(err.Error())
		return nil
	}

	runs := make([]Run, len(sandboxes))
	for i, sb := range sandboxes {
		runs[i] = Run{
			Tool:      sb.Tool,
			Namespace: sb.Namespace,
			Runtime:   sandbox.RuntimeMicrosandbox,
			Image:     sb.Image,
			Status:    sb.Status,
			Name:      sb.Name,
			Ports:     s.msbPorts(sb.Name),
		}
	}
	return runs
}

// runningVMs returns the running VMs, or nothing when msb isn't installed.
func (s *Service) runningVMs() ([]*microsandbox.Sandbox, error) {
	if s.msb.Available() != nil {
		return nil, nil
	}
	return s.msb.ListRunning()
}

// msbTools returns the tool of every running VM, or nothing when msb isn't installed.
func (s *Service) msbTools() ([]string, error) {
	sandboxes, err := s.runningVMs()
	if err != nil {
		return nil, err
	}

	vmTools := make([]string, len(sandboxes))
	for i, sb := range sandboxes {
		if sb.Tool == "" {
			return nil, fmt.Errorf("VM %s runs a tool agentic doesn't know", sb.Name)
		}
		vmTools[i] = sb.Tool
	}
	return vmTools, nil
}

// msbPorts returns VM name's forwarded ports as shownPorts does, or "" with a warning when msb can't read them.
func (s *Service) msbPorts(name string) string {
	ports, err := s.msb.Ports(name)
	if err != nil {
		logging.Warn(err.Error())
		return ""
	}

	entries := make([]string, len(ports))
	for i, port := range ports {
		entries[i] = port.String()
	}
	return shownPorts(entries)
}

// shownPorts joins `docker ps` style port entries like docker does, dropping the loopback address every forward binds.
func shownPorts(entries []string) string {
	shown := make([]string, len(entries))
	for i, entry := range entries {
		shown[i] = strings.TrimPrefix(entry, sandbox.PortLoopback+":")
	}
	return strings.Join(shown, ", ")
}
