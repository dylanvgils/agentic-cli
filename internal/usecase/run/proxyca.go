package run

import (
	"slices"

	"github.com/dylanvgils/agentic-cli/internal/network/certs"
	"github.com/dylanvgils/agentic-cli/internal/network/proxy"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// proxyCAName is the per-run proxy CA's common name.
const proxyCAName = "agentic proxy CA"

// newProxyCA issues rs's proxy CA, scoped to the hosts the proxy decrypts.
func newProxyCA(rs sandbox.RunSpec) (*sandbox.ProxyCA, error) {
	ca, err := certs.NewScopedCA(proxyCAName, decryptedHosts(rs))
	if err != nil {
		return nil, err
	}
	keyPEM, err := ca.KeyPEM()
	if err != nil {
		return nil, err
	}
	return &sandbox.ProxyCA{
		CertPEM: ca.CertPEM(),
		KeyPEM:  keyPEM,
	}, nil
}

// decryptedHosts returns rs's credential and path rule hosts, normalized, without duplicates.
func decryptedHosts(rs sandbox.RunSpec) []string {
	creds := make([]proxy.Credential, 0, len(rs.Credentials))
	for _, cred := range rs.Credentials {
		creds = append(creds, proxy.Credential{Hosts: cred.Hosts})
	}
	rules := make([]proxy.Rule, 0, len(rs.Egress.Rules))
	for _, rule := range rs.Egress.Rules {
		rules = append(rules, proxy.Rule{Host: rule.Host, Paths: rule.Paths})
	}

	hosts := proxy.CredentialHosts(creds)
	for _, host := range proxy.PathHosts(rules) {
		if !slices.Contains(hosts, host) {
			hosts = append(hosts, host)
		}
	}
	return hosts
}
