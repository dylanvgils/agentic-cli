package fetch

import (
	"fmt"
	"net/http"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/infra/github"
	"github.com/dylanvgils/agentic-cli/internal/infra/version"
)

// Fetcher reads latest versions through Transport, each lookup bounded by Timeout.
type Fetcher struct {
	Transport http.RoundTripper
	Timeout   time.Duration
}

// Latest reads src's latest version.
func (f Fetcher) Latest(src version.Source) (string, error) {
	client := &http.Client{
		Transport: f.Transport,
		Timeout:   f.Timeout,
	}
	return Latest(client, src)
}

// Latest reads src's latest version through client.
func Latest(client *http.Client, src version.Source) (string, error) {
	switch src.Format {
	case version.FormatText:
		return fetchText(client, src.Location)
	case version.FormatJSON:
		return fetchJSON(client, src.Location)
	case version.FormatGitHub:
		return github.LatestTag(client, src.Location)
	default:
		return "", fmt.Errorf("unknown version format %q", src.Format)
	}
}
