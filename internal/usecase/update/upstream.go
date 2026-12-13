package update

import (
	"github.com/dylanvgils/agentic-cli/internal/infra/version"
)

// latestToolVersion fetches tool's latest upstream version and compares it against installedLabel; ok is false when the
// result is inconclusive, not a confirmation of being up to date.
func (s *Service) latestToolVersion(tool, installedLabel string) (latest string, newer bool, ok bool) {
	current := version.Parse(installedLabel)
	if current == "" {
		return "", false, false
	}

	cfg, _ := s.tools.Get(tool)
	src := cfg.Build.LatestVersion
	if src == (version.Source{}) {
		return "", false, false
	}

	raw, err := s.upstream.Latest(src)
	if err != nil {
		return "", false, false
	}

	latest = version.Parse(raw)
	return latest, latest != current, true
}
