package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/dylanvgils/agentic-cli/internal/infra/cleanup"
)

// release is the part of a GitHub release this package reads.
type release struct {
	TagName string `json:"tag_name"`
}

// LatestTag returns the tag of repo's latest release (e.g. "github/copilot-cli"), fetched through client.
func LatestTag(client *http.Client, repo string) (string, error) {
	url := apiURL + "/repos/" + repo + "/releases/latest"
	return latestTag(client, url)
}

// latestTag returns the tag_name of the release at url.
func latestTag(client *http.Client, url string) (_ string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer cleanup.Capture(&err, resp.Body.Close)

	if resp.StatusCode == http.StatusUnauthorized {
		return "", errors.New("GitHub API returned HTTP 401; check the GitHub token in GITHUB_TOKEN or agentic secret github-public")
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub API returned HTTP %d", resp.StatusCode)
	}

	var rel release
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return "", err
	}
	return rel.TagName, nil
}
