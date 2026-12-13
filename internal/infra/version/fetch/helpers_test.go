package fetch

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// serveVersion serves body with status and returns its URL.
func serveVersion(t *testing.T, status int, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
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
