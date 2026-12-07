package tools

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/infra/cleanup"
)

const upstreamFetchTimeout = 5 * time.Second

// versionRe matches the first semver-like token in a version label.
var versionRe = regexp.MustCompile(`[0-9]+(\.[0-9]+)*`)

type jsonVersion struct {
	Version string `json:"version"`
}

// Upstream looks up the tools' latest released versions through Transport, http.DefaultTransport when nil.
type Upstream struct {
	Transport http.RoundTripper
}

// LatestToolVersion fetches tool's latest upstream version and compares it against installedLabel; ok is false when the
// result is inconclusive, not a confirmation of being up to date.
func (u Upstream) LatestToolVersion(tool, installedLabel string) (latest string, newer bool, ok bool) {
	current := ParseVersion(installedLabel)
	if current == "" {
		return "", false, false
	}

	fetch := Configs[tool].Build.LatestVersion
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

// fetchTextVersion fetches a plain-text version string from url.
func fetchTextVersion(client *http.Client, url string) (string, error) {
	body, err := fetchBody(client, url)
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(body)), nil
}

// fetchJSONVersion fetches the "version" field of a JSON document at url.
func fetchJSONVersion(client *http.Client, url string) (string, error) {
	body, err := fetchBody(client, url)
	if err != nil {
		return "", err
	}

	var doc jsonVersion
	if err := json.Unmarshal(body, &doc); err != nil {
		return "", err
	}

	if doc.Version == "" {
		return "", fmt.Errorf("%s returned no version", url)
	}

	return doc.Version, nil
}

// fetchBody GETs url through client and returns the body of a 200 response.
func fetchBody(client *http.Client, url string) (_ []byte, err error) {
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer cleanup.Capture(&err, resp.Body.Close)

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s returned HTTP %d", url, resp.StatusCode)
	}

	return io.ReadAll(resp.Body)
}
