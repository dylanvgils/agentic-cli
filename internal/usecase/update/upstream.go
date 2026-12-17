package update

import (
	"github.com/dylanvgils/agentic-cli/internal/infra/version"
)

// latestToolVersion compares src's latest version with installedLabel; !ok means inconclusive.
func (s *Service) latestToolVersion(src version.Source, installedLabel string) (latest string, newer bool, ok bool) {
	current := version.Parse(installedLabel)
	if current == "" {
		return "", false, false
	}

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
