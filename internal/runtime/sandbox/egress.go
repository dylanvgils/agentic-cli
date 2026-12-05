package sandbox

import (
	"fmt"
	"slices"

	"github.com/dylanvgils/agentic-cli/internal/infra/hostname"
)

// Egress modes; EgressOff is the zero value, so a RunSpec without one leaves egress unfiltered.
const (
	EgressOff EgressMode = iota
	EgressEnforce
	EgressMonitor
)

// EgressMode selects whether egress is filtered and whether a disallowed host is blocked or only logged.
type EgressMode int

// AllowRule allows Host on every path, or with Paths only on those, which the runtime decrypts the host's traffic to
// check; Host is exact or a "."/"*." wildcard, exact when it has Paths.
type AllowRule struct {
	Host  string
	Paths []string
}

// ProxyCA is the per-run CA a decrypting proxy issues its certs from and the tool trusts; String and GoString hide
// KeyPEM.
type ProxyCA struct {
	CertPEM []byte
	KeyPEM  []byte
}

// EgressPolicy is what the tool may reach; the runtime decides how to enforce it. Unless Mode is EgressOff, the tool
// reaches only what Rules allow.
type EgressPolicy struct {
	Mode  EgressMode
	Rules []AllowRule // merged allowlist: tool baseline, user hosts and path rules, credential hosts
	// Integrations name tools to route through egress control, e.g. "maven"
	Integrations []string
	// CA is set when the proxy decrypts, for credentials or path rules
	CA *ProxyCA
}

// Enabled reports whether egress is filtered, in either mode.
func (m EgressMode) Enabled() bool {
	return m != EgressOff
}

// String hides KeyPEM from %v and %s.
func (ca ProxyCA) String() string {
	return fmt.Sprintf("{CertPEM:%q KeyPEM:%s}", ca.CertPEM, redactedKey(ca.KeyPEM))
}

// GoString hides KeyPEM from %#v.
func (ca ProxyCA) GoString() string {
	return fmt.Sprintf("sandbox.ProxyCA{CertPEM:%q, KeyPEM:%q}", ca.CertPEM, redactedKey(ca.KeyPEM))
}

// HasPathRules reports whether any rule allows only some paths.
func (p EgressPolicy) HasPathRules() bool {
	return slices.ContainsFunc(p.Rules, func(r AllowRule) bool { return len(r.Paths) > 0 })
}

// DecryptedHosts returns the hosts the proxy decrypts: creds' hosts, then those of rules with paths, normalized and
// without duplicates; the proxy CA is scoped to them.
func DecryptedHosts(creds []Credential, rules []AllowRule) []string {
	var hosts []string
	for _, cred := range creds {
		hosts = append(hosts, cred.Hosts...)
	}
	for _, rule := range rules {
		if len(rule.Paths) > 0 {
			hosts = append(hosts, rule.Host)
		}
	}
	return hostname.NormalizeAll(hosts)
}

// WholeHosts returns the hosts of the rules that allow every path.
func (p EgressPolicy) WholeHosts() []string {
	var hosts []string
	for _, rule := range p.Rules {
		if len(rule.Paths) == 0 {
			hosts = append(hosts, rule.Host)
		}
	}
	return hosts
}

// AllowWhole returns rules with each one allowing every path, for a runtime that can't match paths.
func AllowWhole(rules []AllowRule) []AllowRule {
	whole := make([]AllowRule, len(rules))
	for i, rule := range rules {
		whole[i] = AllowRule{Host: rule.Host}
	}
	return whole
}

// redactedKey returns "[redacted]" for a set key, else "".
func redactedKey(key []byte) string {
	if len(key) == 0 {
		return ""
	}
	return "[redacted]"
}
