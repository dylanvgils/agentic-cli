// Package github holds the token and release lookups for agentic's own GitHub calls.
package github

import (
	"errors"
	"net/http"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/infra/redact"
	"github.com/dylanvgils/agentic-cli/internal/infra/secretstore"
)

// rejectedWarning is warned once when GitHub answers 401 to the token.
const rejectedWarning = "GitHub rejected the token from GITHUB_TOKEN or agentic secret github-public; continuing without it"

// tokenHosts get the token.
var tokenHosts = []string{
	"api.github.com",
	"github.com",
}

// Store returns a stored secret by name.
type Store interface {
	Get(name string) ([]byte, secretstore.Entry, error)
}

// Token is the optional GitHub token, read once on first use.
type Token struct {
	secrets  Store
	once     sync.Once
	value    redact.String
	warnOnce sync.Once
}

// transport adds token to base's requests to tokenHosts.
type transport struct {
	token *Token
	base  http.RoundTripper
}

// NewToken returns a Token from GITHUB_TOKEN, else the github-public secret.
func NewToken(secrets Store) *Token {
	return &Token{secrets: secrets}
}

// Value returns the token, or empty; read errors only warn.
func (t *Token) Value() redact.String {
	t.once.Do(t.resolve)
	return t.value
}

// Transport returns a RoundTripper that sends the token to GitHub only.
func (t *Token) Transport() http.RoundTripper {
	return transport{
		token: t,
		base:  http.DefaultTransport,
	}
}

// warnRejected warns once that GitHub rejected the token.
func (t *Token) warnRejected() {
	t.warnOnce.Do(func() { logging.Warn(rejectedWarning) })
}

// resolve reads the token into value.
func (t *Token) resolve() {
	if token := os.Getenv(TokenEnv); token != "" {
		t.value = redact.String(token)
		return
	}

	value, err := t.readSecret()
	if err != nil {
		logging.Warnf("reading the GitHub token, continuing without it: %v", err)
		return
	}
	t.value = value
}

// readSecret returns the stored token, or empty when there is none.
func (t *Token) readSecret() (redact.String, error) {
	data, entry, err := t.secrets.Get(TokenSecret)
	if errors.Is(err, secretstore.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	value, err := secretstore.CheckValue(TokenSecret, data)
	if err != nil {
		return "", err
	}

	notice := entry.ExpiryNotice(time.Now())
	if notice != "" {
		logging.Warn(notice)
	}
	return redact.String(value), nil
}

// RoundTrip adds the token when authorizes allows it, and resends a bodyless request without it on 401.
func (t transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if !t.authorizes(req) {
		return t.base.RoundTrip(req)
	}

	token := t.token.Value()
	if token == "" {
		return t.base.RoundTrip(req)
	}

	authorized := req.Clone(req.Context())
	authorized.Header.Set("Authorization", "Bearer "+token.Reveal())
	resp, err := t.base.RoundTrip(authorized)
	if err != nil || !retriesAnonymously(req, resp) {
		return resp, err
	}

	_ = resp.Body.Close()
	t.token.warnRejected()
	return t.base.RoundTrip(req)
}

// authorizes reports whether req is an https GitHub request without Authorization.
func (t transport) authorizes(req *http.Request) bool {
	gitHub := slices.Contains(tokenHosts, req.URL.Hostname())
	secure := req.URL.Scheme == "https"
	unset := req.Header.Get("Authorization") == ""
	return gitHub && secure && unset
}

// retriesAnonymously reports whether resp rejected the token and req, having no body, can be sent again.
func retriesAnonymously(req *http.Request, resp *http.Response) bool {
	rejected := resp.StatusCode == http.StatusUnauthorized
	bodyless := req.Body == nil || req.Body == http.NoBody
	return rejected && bodyless
}
