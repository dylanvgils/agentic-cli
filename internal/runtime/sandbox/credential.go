package sandbox

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/redact"
)

// placeholderPrefix marks a default placeholder as agentic's stand-in.
const placeholderPrefix = "agentic-"

// PlaceholderFormat is the shape a credential's placeholder must have for its tool to send it.
type PlaceholderFormat string

// PlaceholderGitHubPAT looks like a fine-grained GitHub PAT, which Copilot CLI requires on a ghe.com tenant.
const PlaceholderGitHubPAT PlaceholderFormat = "github-pat"

// Credential is a secret the runtime substitutes for a placeholder on requests to Hosts.
type Credential struct {
	Name    string   // env var carrying the placeholder; internal for a registry login
	Aliases []string // further env vars carrying the same placeholder
	Hosts   []string
	Headers []string // headers the secret may be substituted in
	Secret  redact.String
	HostEnv []string          // plain KEY=VALUE tool env, not secret, e.g. GH_HOST
	Format  PlaceholderFormat // empty for the runtime's default
	// Username marks a Docker registry login, kept in the docker client config
	Username string
	// PullOnly limits a Docker registry login to pulls
	PullOnly bool
	// ExchangesToken marks Hosts that swap the key for a token the tool sends instead
	ExchangesToken bool
}

// IsRegistryLogin reports whether c logs docker in to its host.
func (c Credential) IsRegistryLogin() bool {
	return c.Username != ""
}

// EnvNames returns the tool env vars carrying the placeholder.
func (c Credential) EnvNames() []string {
	if c.IsRegistryLogin() {
		return nil
	}

	names := []string{c.Name}
	return append(names, c.Aliases...)
}

// RegistryLogin returns c as a login with placeholder as the password.
func (c Credential) RegistryLogin(placeholder string) RegistryLogin {
	return RegistryLogin{
		Host:        c.Hosts[0],
		Username:    c.Username,
		Placeholder: placeholder,
	}
}

// String names the credential by its env var and hosts.
func (c Credential) String() string {
	return c.Name + "@" + strings.Join(c.Hosts, ",")
}

// NewPlaceholder returns a random placeholder in format.
func NewPlaceholder(format PlaceholderFormat) (string, error) {
	if format == PlaceholderGitHubPAT {
		return githubPATPlaceholder()
	}

	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate placeholder: %w", err)
	}
	return placeholderPrefix + hex.EncodeToString(b), nil
}

// githubPATPlaceholder returns a random github_pat_<22>_<59>, the fine-grained PAT shape.
func githubPATPlaceholder() (string, error) {
	b := make([]byte, 22+59)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate placeholder: %w", err)
	}

	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return "github_pat_" + string(b[:22]) + "_" + string(b[22:]), nil
}
