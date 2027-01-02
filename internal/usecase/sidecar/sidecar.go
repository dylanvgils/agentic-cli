package sidecar

import (
	"fmt"

	"github.com/dylanvgils/agentic-cli/internal/image/sidecars"
	"github.com/dylanvgils/agentic-cli/internal/infra/buildinfo"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
)

// Ensure refreshes the image of each enabled sidecar when needed.
func (s *Service) Ensure(proxy, dind bool, registry string) error {
	if proxy {
		if err := s.ensureProxy(registry); err != nil {
			return err
		}
	}

	if dind {
		return s.ensureDind(registry)
	}

	return nil
}

// BuildProxy builds the proxy image unconditionally for `agentic proxy build/update`, then prunes what the build left behind.
func (s *Service) BuildProxy(opts sidecars.BuildOptions) error {
	if err := s.buildProxy(opts); err != nil {
		return err
	}

	// Best effort: a failed cleanup never fails the build
	_, _ = s.docker.PruneImages()
	return nil
}

// ensureProxy builds the proxy image if missing or outdated; a failed refresh only warns.
func (s *Service) ensureProxy(registry string) error {
	info, err := s.docker.InspectImage(sidecars.ProxyImage)
	if err != nil {
		return err
	}

	reason := docker.ImageRefreshReason(info, 0)
	if reason == "" {
		return nil
	}

	logging.Infof("building %s (%s)...", sidecars.ProxyImage, reason)
	err = s.buildProxy(sidecars.BuildOptions{Registry: registry})
	if err != nil && info != nil {
		logging.Warnf("could not refresh %s, using the image of agentic %s, which may lack newer protections: %v", sidecars.ProxyImage, info.CLIVersion, err)
		return nil
	}

	if err != nil {
		return fmt.Errorf("build the egress proxy image (a run without injected credentials can skip it with --no-proxy): %w", err)
	}

	return nil
}

// ensureDind builds the DinD image if missing, outdated or stale; a failed refresh only warns so offline runs work.
func (s *Service) ensureDind(registry string) error {
	info, err := s.docker.InspectImage(sidecars.DindImage)
	if err != nil {
		return err
	}

	reason := docker.ImageRefreshReason(info, sidecars.DindImageMaxAge)
	if reason == "" {
		return nil
	}

	logging.Infof("building %s (%s)...", sidecars.DindImage, reason)
	err = s.docker.BuildDindImage(sidecars.DindImage, sidecars.BuildOptions{Registry: registry})
	if err != nil && info != nil {
		logging.Warnf("could not refresh %s, using the existing image: %v", sidecars.DindImage, err)
		return nil
	}
	return err
}

// buildProxy builds the proxy image; ensureProxy uses it directly so `agentic run` never prunes.
func (s *Service) buildProxy(opts sidecars.BuildOptions) error {
	sourceDir := buildinfo.DevSourceDir(sidecars.ProxyModulePath)
	return s.docker.BuildProxyImage(sidecars.ProxyImage, buildinfo.Version, sourceDir, opts)
}
