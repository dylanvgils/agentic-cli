package selfupdate

import "github.com/dylanvgils/agentic-cli/internal/infra/github"

// LatestVersion fetches the latest release tag name from GitHub.
func (r Releases) LatestVersion() (string, error) {
	client := r.client()
	return github.LatestTag(client, repo)
}
