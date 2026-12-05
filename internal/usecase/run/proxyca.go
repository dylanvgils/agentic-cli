package run

import (
	"fmt"
	"slices"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/network/certs"
	"github.com/dylanvgils/agentic-cli/internal/network/proxy"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

const (
	// proxyCAName is the per-run proxy CA's common name.
	proxyCAName = "agentic proxy CA"

	// caBundleFileName is the CA bundle's name in the run's temp dir.
	caBundleFileName = "ca-bundle.crt"
)

// prepareProxyTrust issues c's proxy CA when the proxy decrypts and returns it with its CA bundle mount.
func (s *Service) prepareProxyTrust(c runConfig, id sandbox.RunID) (*sandbox.ProxyCA, string, error) {
	if !proxyDecrypts(c) {
		return nil, "", nil
	}
	if err := checkProxyTrust(c.Target, c.Image); err != nil {
		return nil, "", err
	}

	ca, err := newProxyCA(sandboxCredentials(c.Egress.Credentials), proxyRules(c))
	if err != nil {
		return nil, "", fmt.Errorf("issue proxy CA: %w", err)
	}
	mount, err := s.writeCABundle(c, id, ca.CertPEM)
	if err != nil {
		return nil, "", err
	}
	return ca, mount, nil
}

// writeCABundle writes the image's roots plus caPEM and returns its read-only mount over the system bundle.
func (s *Service) writeCABundle(c runConfig, id sandbox.RunID, caPEM []byte) (string, error) {
	roots, err := s.systemRoots(c)
	if err != nil {
		return "", err
	}

	path, err := sandbox.WriteRunFile(id, caBundleFileName, caBundle(roots, caPEM))
	if err != nil {
		return "", fmt.Errorf("write CA bundle: %w", err)
	}
	return sandbox.VolumeMount(path, tools.SystemCABundlePath, sandbox.VolumeOptions{ReadOnly: true}), nil
}

// systemRoots returns the image's system CA bundle; none in a dry run, which starts no container.
func (s *Service) systemRoots(c runConfig) ([]byte, error) {
	if c.DryRun {
		return nil, nil
	}
	return s.docker.ReadImageFile(c.Target.ImageName, tools.SystemCABundlePath)
}

// proxyDecrypts reports whether c's proxy terminates TLS, for credentials or path rules.
func proxyDecrypts(c runConfig) bool {
	if !c.Runtime.Caps.CredentialsViaProxy {
		return false
	}
	if len(c.Egress.Credentials) > 0 {
		return true
	}

	policy := sandbox.EgressPolicy{Rules: proxyRules(c)}
	return c.Egress.Mode.Enabled() && policy.HasPathRules()
}

// newProxyCA issues a CA scoped to the hosts the proxy decrypts.
func newProxyCA(creds []sandbox.Credential, rules []sandbox.AllowRule) (*sandbox.ProxyCA, error) {
	ca, err := certs.NewScopedCA(proxyCAName, decryptedHosts(creds, rules))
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

// decryptedHosts returns the credential and path rule hosts, normalized, without duplicates.
func decryptedHosts(creds []sandbox.Credential, rules []sandbox.AllowRule) []string {
	hosts := credentialHosts(creds)
	for _, host := range pathHosts(rules) {
		if !slices.Contains(hosts, host) {
			hosts = append(hosts, host)
		}
	}
	return hosts
}

// credentialHosts returns creds' hosts, normalized, without duplicates.
func credentialHosts(creds []sandbox.Credential) []string {
	converted := make([]proxy.Credential, 0, len(creds))
	for _, cred := range creds {
		converted = append(converted, proxy.Credential{Hosts: cred.Hosts})
	}
	return proxy.CredentialHosts(converted)
}

// pathHosts returns the hosts of rules with paths, normalized, without duplicates.
func pathHosts(rules []sandbox.AllowRule) []string {
	converted := make([]proxy.Rule, 0, len(rules))
	for _, rule := range rules {
		converted = append(converted, proxy.Rule{
			Host:  rule.Host,
			Paths: rule.Paths,
		})
	}
	return proxy.PathHosts(converted)
}

// caBundle returns roots with caPEM appended.
func caBundle(roots, caPEM []byte) string {
	return string(roots) + "\n" + string(caPEM)
}

// checkProxyTrustEnv refuses env entries for the vars agentic sets to trust the proxy CA.
func checkProxyTrustEnv(env []string) error {
	for _, entry := range env {
		if name := envKey(entry); isProxyTrustEnvName(name) {
			return fmt.Errorf("--env: %q is set by agentic when the proxy decrypts TLS", name)
		}
	}
	return nil
}

// proxyTrustEnv points the clients that ignore the system bundle at it.
func proxyTrustEnv() []string {
	env := make([]string, 0, len(tools.ProxyTrustEnvNames))
	for _, name := range tools.ProxyTrustEnvNames {
		env = append(env, sandbox.EnvEntry(name, tools.SystemCABundlePath))
	}
	return env
}
