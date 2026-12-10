package version

import (
	"fmt"
	"net/http"
	"net/http/httptest"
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
