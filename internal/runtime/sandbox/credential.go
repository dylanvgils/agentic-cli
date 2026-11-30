package sandbox

import (
	"fmt"
	"strings"
)

// PlaceholderFormat is the shape a credential's placeholder must have for its tool to send it.
type PlaceholderFormat string

// PlaceholderGitHubPAT looks like a fine-grained GitHub PAT, which Copilot CLI requires on a ghe.com tenant.
const PlaceholderGitHubPAT PlaceholderFormat = "github-pat"

// Credential is a secret the runtime substitutes for a placeholder on requests to Hosts; Secret is never printed.
type Credential struct {
	Name    string   // env var carrying the placeholder
	Aliases []string // further env vars carrying the same placeholder
	Hosts   []string
	Headers []string // headers the secret may be substituted in
	Secret  string
	HostEnv []string          // plain KEY=VALUE tool env, not secret, e.g. GH_HOST
	Format  PlaceholderFormat // empty for the runtime's default
}

// String hides Secret, so printing a credential never leaks it.
func (c Credential) String() string {
	return fmt.Sprintf("%s@%s: [redacted]", c.Name, strings.Join(c.Hosts, ","))
}
