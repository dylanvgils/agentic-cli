package proxy

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/redact"
	"github.com/dylanvgils/agentic-cli/internal/infra/urlmatch"
)

// minPlaceholderLen keeps placeholders long enough that no real header value contains one by chance.
const minPlaceholderLen = 16

// reservedHeaders are dropped or overridden by the reverse proxy, so a secret in them would silently go nowhere.
var reservedHeaders = []string{
	"Connection",
	"Content-Length",
	"Host",
	"Keep-Alive",
	"Proxy-Connection",
	"Te",
	"Trailer",
	"Transfer-Encoding",
	"Upgrade",
}

// Credential is a secret for HTTPS requests to Hosts: the proxy swaps Placeholder for Secret in the tool's own Headers.
type Credential struct {
	Hosts       []string // exact hostnames or IPs; wildcards are rejected
	Headers     []string
	Placeholder string
	Secret      redact.String
	// Registry marks a Docker registry login
	Registry bool
	// PullOnly refuses requests that could change anything on Hosts
	PullOnly bool
}

// credentialFile is a Credential as the credentials file holds it, with the secret in plain text.
type credentialFile struct {
	Hosts       []string `json:"hosts"`
	Headers     []string `json:"headers"`
	Placeholder string   `json:"placeholder"`
	Secret      string   `json:"secret"`
	Registry    bool     `json:"registry,omitempty"`
	PullOnly    bool     `json:"pull_only,omitempty"`
}

// MarshalCredentials encodes creds as the credentials file LoadCredentials reads, secrets included.
func MarshalCredentials(creds []Credential) ([]byte, error) {
	entries := make([]credentialFile, 0, len(creds))
	for _, cred := range creds {
		entries = append(entries, credentialFile{
			Hosts:       cred.Hosts,
			Headers:     cred.Headers,
			Placeholder: cred.Placeholder,
			Secret:      cred.Secret.Reveal(),
			Registry:    cred.Registry,
			PullOnly:    cred.PullOnly,
		})
	}
	return json.Marshal(entries)
}

// LoadCredentials reads the host-written JSON credential list, rejecting invalid entries and hosts listed twice.
func LoadCredentials(path string) ([]Credential, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read proxy credentials: %w", err)
	}

	var entries []credentialFile
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("parse proxy credentials %q: %w", path, err)
	}

	creds := make([]Credential, 0, len(entries))
	for _, entry := range entries {
		creds = append(creds, Credential{
			Hosts:       entry.Hosts,
			Headers:     entry.Headers,
			Placeholder: entry.Placeholder,
			Secret:      redact.String(entry.Secret),
			Registry:    entry.Registry,
			PullOnly:    entry.PullOnly,
		})
	}

	if err := ValidateCredentials(creds); err != nil {
		return nil, err
	}
	return creds, nil
}

// ValidateCredentials rejects invalid entries, duplicate hosts and overlapping placeholders; errors never hold secrets.
func ValidateCredentials(creds []Credential) error {
	for i, cred := range creds {
		if err := ValidateCredential(cred); err != nil {
			return fmt.Errorf("proxy credential %d: %w", i, err)
		}
	}

	if err := validateUniqueHosts(creds); err != nil {
		return err
	}
	return validatePlaceholders(creds)
}

// ValidateCredential checks one credential's hosts, headers, placeholder and secret; errors never hold the secret.
func ValidateCredential(cred Credential) error {
	if err := validateHosts(cred.Hosts); err != nil {
		return err
	}
	if err := validateHeaders(cred.Headers); err != nil {
		return err
	}

	if !validPlaceholder(cred.Placeholder) {
		return fmt.Errorf("placeholder must be at least %d letters, digits, - or _", minPlaceholderLen)
	}
	secret := cred.Secret.Reveal()
	if !validHeaderValue(secret) {
		return fmt.Errorf("invalid secret")
	}
	return nil
}

// validateUniqueHosts rejects a host listed in more than one credential.
func validateUniqueHosts(creds []Credential) error {
	seen := make(map[string]bool)
	for _, cred := range creds {
		for _, host := range cred.Hosts {
			host = urlmatch.NormalizeHost(host)
			if seen[host] {
				return fmt.Errorf("host %s is listed in more than one credential", host)
			}
			seen[host] = true
		}
	}
	return nil
}

// validatePlaceholders rejects a placeholder inside another, which would swap in the wrong secret.
func validatePlaceholders(creds []Credential) error {
	for i, a := range creds {
		for _, b := range creds[i+1:] {
			if strings.Contains(a.Placeholder, b.Placeholder) || strings.Contains(b.Placeholder, a.Placeholder) {
				return fmt.Errorf("placeholders %s and %s overlap", a.Placeholder, b.Placeholder)
			}
		}
	}
	return nil
}

// validateHosts requires at least one host, each an exact hostname or IP.
func validateHosts(hosts []string) error {
	if len(hosts) == 0 {
		return fmt.Errorf("no hosts")
	}

	for _, host := range hosts {
		normalized := urlmatch.NormalizeHost(host)
		if !urlmatch.ValidHost(normalized) {
			return fmt.Errorf("invalid host %q: must be an exact hostname or IP, without wildcards", host)
		}
	}
	return nil
}

// validateHeaders requires at least one header, each one that can be injected.
func validateHeaders(headers []string) error {
	if len(headers) == 0 {
		return fmt.Errorf("no headers")
	}

	for _, header := range headers {
		if err := validateHeader(header); err != nil {
			return err
		}
	}
	return nil
}

// validateHeader rejects a malformed header name or one the reverse proxy drops or overrides.
func validateHeader(name string) error {
	if !validHeaderName(name) {
		return fmt.Errorf("invalid header name %q", name)
	}
	canonical := http.CanonicalHeaderKey(name)
	if slices.Contains(reservedHeaders, canonical) {
		return fmt.Errorf("header %s cannot be injected", name)
	}
	return nil
}

// validHeaderName reports whether name is a non-empty RFC 9110 token.
func validHeaderName(name string) bool {
	if name == "" {
		return false
	}

	for _, c := range name {
		if !isAlphaNum(c) && !strings.ContainsRune("!#$%&'*+-.^_`|~", c) {
			return false
		}
	}
	return true
}

// validHeaderValue reports whether value is non-empty and free of control characters other than tab.
func validHeaderValue(value string) bool {
	if value == "" {
		return false
	}

	for _, c := range value {
		if (c < 0x20 && c != '\t') || c == 0x7f {
			return false
		}
	}
	return true
}

// validPlaceholder reports whether placeholder is long enough and survives header values and Basic encoding.
func validPlaceholder(placeholder string) bool {
	if len(placeholder) < minPlaceholderLen {
		return false
	}
	for _, c := range placeholder {
		if !isAlphaNum(c) && c != '-' && c != '_' {
			return false
		}
	}
	return true
}

// isAlphaNum reports whether c is an ASCII letter or digit.
func isAlphaNum(c rune) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}
