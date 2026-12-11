package tools

import (
	"fmt"
	"net/http"
	"regexp"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/image/tool"
	"github.com/dylanvgils/agentic-cli/internal/infra/github"
	"github.com/dylanvgils/agentic-cli/internal/infra/version"
)

const upstreamFetchTimeout = 5 * time.Second

// versionRe matches the first semver-like token in a version label.
var versionRe = regexp.MustCompile(`[0-9]+(\.[0-9]+)*`)

// Upstream looks up the latest versions of Tools through Transport.
type Upstream struct {
	Transport http.RoundTripper
	Tools     *tool.Registry
}

// LatestToolVersion fetches tool name's latest upstream version and compares it against installedLabel; ok is false when the
// result is inconclusive, not a confirmation of being up to date.
func (u Upstream) LatestToolVersion(name, installedLabel string) (latest string, newer bool, ok bool) {
	current := ParseVersion(installedLabel)
	if current == "" {
		return "", false, false
	}

	cfg, _ := u.Tools.Get(name)
	src := cfg.Build.LatestVersion
	if src == (tool.LatestVersion{}) {
		return "", false, false
	}

	client := &http.Client{
		Transport: u.Transport,
		Timeout:   upstreamFetchTimeout,
	}
	raw, err := fetchLatest(client, src)
	if err != nil {
		return "", false, false
	}

	latest = ParseVersion(raw)
	return latest, latest != current, true
}

// fetchLatest reads src's latest version.
func fetchLatest(client *http.Client, src tool.LatestVersion) (string, error) {
	switch src.Format {
	case tool.VersionText:
		return version.FetchText(client, src.Source)
	case tool.VersionJSON:
		return version.FetchJSON(client, src.Source)
	case tool.VersionGitHub:
		return github.LatestTag(client, src.Source)
	default:
		return "", fmt.Errorf("unknown version format %q", src.Format)
	}
}

// ParseVersion extracts the first semver-like token from s, for normalizing version labels.
func ParseVersion(s string) string {
	return versionRe.FindString(s)
}
