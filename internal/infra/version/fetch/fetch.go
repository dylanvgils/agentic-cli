// Package fetch reads published latest versions over HTTP.
package fetch

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/cleanup"
)

// jsonVersion is a JSON document with a "version" field.
type jsonVersion struct {
	Version string `json:"version"`
}

// fetchText fetches a plain-text version string from url.
func fetchText(client *http.Client, url string) (string, error) {
	body, err := fetchBody(client, url)
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(body)), nil
}

// fetchJSON fetches the "version" field of a JSON document at url.
func fetchJSON(client *http.Client, url string) (string, error) {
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

// fetchBody returns url's body when it answers 200.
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
