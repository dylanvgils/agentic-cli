// Package github talks to GitHub for agentic's own calls: the optional token and its transport, and release lookups.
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

// tokenHosts are the hosts Token's transport sends the token to.
var tokenHosts = []string{
	"api.github.com",
	"github.com",
}

// Store returns a stored secret by name; secretstore.ErrNotFound when it isn't stored.
type Store interface {
	Get(name string) ([]byte, secretstore.Entry, error)
}

// Token is the optional GitHub token of agentic's own calls, read once, on first use.
type Token struct {
	secrets Store
	once    sync.Once
	value   redact.String
}

// transport adds token to base's requests to tokenHosts.
type transport struct {
	token *Token
	base  http.RoundTripper
}

// NewToken returns a Token read from the host's GITHUB_TOKEN, else the stored github-public secret.
func NewToken(secrets Store) *Token {
	return &Token{secrets: secrets}
}

// Value returns the token, or empty without one; a secret that can't be read is warned about and skipped.
func (t *Token) Value() redact.String {
	t.once.Do(t.resolve)
	return t.value
}

// Transport returns an http.DefaultTransport that sends the token to GitHub's hosts only.
func (t *Token) Transport() http.RoundTripper {
	return transport{
		token: t,
		base:  http.DefaultTransport,
	}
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

// readSecret returns the stored TokenSecret, warning when it expires soon; empty when it isn't stored.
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

// RoundTrip sends req through base, with the token when req goes to GitHub over https and has no Authorization yet.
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
	return t.base.RoundTrip(authorized)
}

// authorizes reports whether req should carry the token.
func (t transport) authorizes(req *http.Request) bool {
	gitHub := slices.Contains(tokenHosts, req.URL.Hostname())
	secure := req.URL.Scheme == "https"
	unset := req.Header.Get("Authorization") == ""
	return gitHub && secure && unset
}
