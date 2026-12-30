package update

import (
	"fmt"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/image/buildsteps"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/buildinfo"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
)

// updateImage reports what changed for t's image, then keeps or rebuilds it.
func (s *Service) updateImage(t Target) error {
	logging.Step(t.Image)

	cfg, err := agentichome.LoadConfig(s.home)
	if err != nil {
		return err
	}

	requested := t.Opts
	requested.AptRefresh = docker.AptRefresh(cfg.AptRefresh())

	info, err := s.docker.InspectImage(t.Image)
	if err != nil {
		info = nil
	}

	toolUpToDate := s.toolUpToDate(t.Tool, info)
	s.reportRequest(t, info)
	reportAptRefresh(info, requested.AptRefresh)
	reportSkippedChecksum(info, requested)

	// With other inputs, the old key can match an older install
	sameInstall := toolUpToDate && docker.SameInputs(info, t.Tool, s.layers, requested)

	target := t
	target.Opts = rebuildOpts(requested, info, sameInstall)

	unchanged := sameInstall && info.CLIVersion == buildinfo.Version
	if !unchanged || target.Opts.NoCache {
		return s.rebuild(target)
	}

	current, err := s.baseCurrent(target)
	if err != nil || current {
		return err
	}

	return s.rebuild(target)
}

// toolUpToDate reports info's version of t against upstream; false when unbuilt or inconclusive.
func (s *Service) toolUpToDate(t tools.Tool, info *docker.ImageInfo) bool {
	if info == nil {
		return false
	}

	latest, newer, ok := s.latestToolVersion(t.Build.LatestVersion, info.Version)
	reportBeforeUpdate(info.Version, latest, newer, ok)
	return ok && !newer
}

// baseCurrent reports whether t's image is on the current base; without a due pull it is.
func (s *Service) baseCurrent(t Target) (bool, error) {
	if !t.Opts.Pull {
		return true, nil
	}

	base := buildsteps.DebianImageFor(t.Opts.Registry, t.Opts.Versions[layers.BaseName])
	current, err := s.docker.PullBase(t.Image, base)
	if err != nil {
		return false, err
	}

	if !current {
		logging.Detailf("base image: new %s", base)
		return false, nil
	}

	if err := s.recordBaseCheck(t.Image); err != nil {
		logging.Warnf("could not record the base image check of %s: %v", t.Image, err)
	}

	return true, nil
}

// recordBaseCheck records image's base as checked now.
func (s *Service) recordBaseCheck(image string) error {
	state, err := agentichome.LoadState(s.home)
	if err != nil {
		return err
	}

	return state.MarkBaseChecked(image, time.Now(), s.home)
}

// rebuild builds t's image and stores its custom installs.
func (s *Service) rebuild(t Target) error {
	if err := agentichome.SaveCustomInstalls(s.home, t.Opts.CustomInstalls); err != nil {
		return fmt.Errorf("save custom installs: %w", err)
	}

	if err := s.docker.BuildTool(t.Tool, t.Image, t.Opts); err != nil {
		return err
	}

	// A prune during the build may have removed them
	if err := agentichome.SaveCustomInstalls(s.home, t.Opts.CustomInstalls); err != nil {
		logging.Warnf("could not store the custom installs of %s: %v", t.Image, err)
	}

	return nil
}

// rebuildOpts returns the final options of a rebuild; info is nil for an unbuilt image.
func rebuildOpts(requested toolimage.BuildOptions, info *docker.ImageInfo, sameInstall bool) toolimage.BuildOptions {
	opts := requested
	opts.CacheBust = rebuildCacheBust(requested, info, sameInstall)

	var installed []string
	if info != nil {
		opts.Pulled = info.Pulled
		opts.BaseOverride = recoveredBaseOverride(info, requested)
		opts.AptPackages, installed = recoveredAptPackages(info, requested)
	}

	opts.VerifyApt = hasNewAptPackages(requested.AptPackages, installed)
	return opts
}

// rebuildCacheBust returns info's cache bust if sameInstall, else opts'.
func rebuildCacheBust(opts toolimage.BuildOptions, info *docker.ImageInfo, sameInstall bool) string {
	if sameInstall && !opts.NeedsNewCacheBust() {
		return info.CacheBust
	}

	return opts.CacheBust
}
