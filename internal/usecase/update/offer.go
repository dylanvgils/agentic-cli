package update

import (
	"fmt"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/infra/version"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
)

// checkInterval bounds how often `agentic run` re-checks a tool's upstream version.
const checkInterval = 6 * time.Hour

// Offer checks upstream for a newer version of tool at most once per checkInterval and, when prompter accepts,
// rebuilds image with its recovered options; only a confirmed update that fails returns an error.
func (s *Service) Offer(tool, image string, project agenticrc.Project, prompter Prompter) error {
	if !precedence.CheckUpdates(project.Config) {
		return nil
	}

	installed, latest, ok := s.fetchIfDue(tool, image)
	if !ok || !prompter.OfferToolUpdate(tool, installed, latest) {
		return nil
	}

	if err := s.applyRecovered(tool, image, project, prompter); err != nil {
		return fmt.Errorf("update failed: %w - run: agentic update %s", err, tool)
	}
	return nil
}

// fetchIfDue fetches tool's latest upstream version if due, saves the check timestamp on success (so a failed fetch
// retries instead of backing off), and returns (installed, latest, true) if newer.
func (s *Service) fetchIfDue(tool, image string) (installed, latest string, ok bool) {
	state, err := agentichome.LoadState(s.home)
	if err != nil {
		return "", "", false
	}
	if !shouldCheck(state.LastToolVersionCheck, tool) {
		return "", "", false
	}

	info, err := s.docker.InspectImage(image)
	if err != nil || info == nil {
		return "", "", false
	}

	// Only a built-in tool has a version source
	builtin, _ := s.tools.Builtin(tool)
	latestVersion, newer, fetchOK := s.latestToolVersion(builtin.Build.LatestVersion, info.Version)
	if !fetchOK {
		return "", "", false
	}
	_ = state.MarkToolChecked(tool, time.Now(), s.home)
	if !newer {
		return "", "", false
	}

	return version.Parse(info.Version), latestVersion, true
}

// applyRecovered rebuilds image with its recovered options once approver approved changed build settings.
func (s *Service) applyRecovered(tool, image string, project agenticrc.Project, approver agentichome.SettingsApprover) error {
	approved, err := agentichome.CheckSettings(project, s.home, agenticrc.PhaseBuild, approver)
	if err != nil {
		return err
	}

	rc := approved.Config()
	info, err := s.docker.InspectImage(image)
	if err != nil {
		info = nil
	}
	target, err := s.target(tool, image, info, rc)
	if err != nil {
		return err
	}

	target.Opts = toolimage.BuildOptions{CustomInstalls: rc.Build.CustomInstalls}
	if info != nil {
		target.Opts = recoverOpts(s.home, info, target.Opts)
	}

	target.Opts.CacheBust = docker.NewCacheBust()

	return s.updateImage(target)
}

// shouldCheck reports whether tool is due for a check: never checked, or the interval has elapsed.
func shouldCheck(lastChecks map[string]time.Time, tool string) bool {
	last, ok := lastChecks[tool]
	if !ok {
		return true
	}
	return time.Since(last) >= checkInterval
}
