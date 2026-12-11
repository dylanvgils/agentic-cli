package tools

import (
	"io"
	"net/http"
	"strings"
)

// testRegistry returns a registry of tools with only names.
func testRegistry() *Registry {
	return NewRegistry(
		Tool{Name: "opencode"},
		Tool{Name: "claude"},
		Tool{Name: "copilot"},
	)
}

// fetchingRegistry returns a registry of claude with src as LatestVersion.
func fetchingRegistry(src LatestVersion) *Registry {
	claude := Tool{
		Name:  "claude",
		Build: Build{LatestVersion: src},
	}
	return NewRegistry(claude)
}

// recordingTransport answers with body or err and records the URLs.
type recordingTransport struct {
	body string
	err  error
	urls []string
}

func (r *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r.urls = append(r.urls, req.URL.String())
	if r.err != nil {
		return nil, r.err
	}
	body := io.NopCloser(strings.NewReader(r.body))
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       body,
		Request:    req,
	}, nil
}
