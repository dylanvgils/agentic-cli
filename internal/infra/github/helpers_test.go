package github

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/infra/secretstore"
)

// expiredKey names the secret a fakeStore reports as expired since 2020-01-01.
const expiredKey = "_expired"

// fakeStore is an in-memory Store of name to value.
type fakeStore map[string]string

// failingStore is a Store whose every Get fails with err.
type failingStore struct {
	err error
}

// countingStore is a Store that counts its Gets.
type countingStore struct {
	Store
	gets int
}

// rejectingTransport records its requests and answers 401 to those with Authorization, else 200.
type rejectingTransport struct {
	reqs []*http.Request
}

// recordingTransport records its last request and answers 200 with body.
type recordingTransport struct {
	body string
	req  *http.Request
}

func (s fakeStore) Get(name string) ([]byte, secretstore.Entry, error) {
	value, ok := s[name]
	if !ok {
		return nil, secretstore.Entry{}, fmt.Errorf("%w: %s", secretstore.ErrNotFound, name)
	}
	entry := secretstore.Entry{Name: name}
	if s[expiredKey] == name {
		entry.Expires = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	return []byte(value), entry, nil
}

func (s failingStore) Get(string) ([]byte, secretstore.Entry, error) {
	return nil, secretstore.Entry{}, s.err
}

func (s *countingStore) Get(name string) ([]byte, secretstore.Entry, error) {
	s.gets++
	return s.Store.Get(name)
}

func (r *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r.req = req
	response := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(r.body)),
		Request:    req,
	}
	return response, nil
}

func (r *rejectingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r.reqs = append(r.reqs, req)
	status := http.StatusOK
	if req.Header.Get("Authorization") != "" {
		status = http.StatusUnauthorized
	}
	response := &http.Response{
		StatusCode: status,
		Body:       http.NoBody,
		Request:    req,
	}
	return response, nil
}

// stubStatusServer answers every request with status and body.
func stubStatusServer(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv
}
