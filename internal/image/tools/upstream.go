package tools

import (
	"net/http"
	"regexp"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/image/tool"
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
	fetch := cfg.Build.LatestVersion
	if fetch == nil {
		return "", false, false
	}

	client := &http.Client{
		Transport: u.Transport,
		Timeout:   upstreamFetchTimeout,
	}
	raw, err := fetch(client)
	if err != nil {
		return "", false, false
	}

	latest = ParseVersion(raw)
	return latest, latest != current, true
}

// ParseVersion extracts the first semver-like token from s, for normalizing version labels.
func ParseVersion(s string) string {
	return versionRe.FindString(s)
}
