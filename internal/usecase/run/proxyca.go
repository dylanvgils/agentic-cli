package run

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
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

// prepareProxyTrust issues c's proxy CA when the proxy decrypts and writes run id's CA bundle, the image's system
// bundle plus the CA, returning the CA and the bundle's read-only mount over the system one.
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
	roots, err := s.systemRoots(c)
	if err != nil {
		return nil, "", err
	}

	path := filepath.Join(sandbox.RunTempDir(id), caBundleFileName)
	if err := hostfs.Private.WriteFile(path, caBundle(roots, ca.CertPEM)); err != nil {
		return nil, "", fmt.Errorf("write CA bundle: %w", err)
	}
	return ca, sandbox.VolumeMount(path, tools.SystemCABundlePath, sandbox.VolumeOptions{ReadOnly: true}), nil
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
	pathRules := c.Egress.Mode.Enabled() && slices.ContainsFunc(proxyRules(c), func(r sandbox.AllowRule) bool { return len(r.Paths) > 0 })
	return c.Runtime.Caps.CredentialsViaProxy && (len(c.Egress.Credentials) > 0 || pathRules)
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
	proxyCreds := make([]proxy.Credential, 0, len(creds))
	for _, cred := range creds {
		proxyCreds = append(proxyCreds, proxy.Credential{Hosts: cred.Hosts})
	}
	proxyRules := make([]proxy.Rule, 0, len(rules))
	for _, rule := range rules {
		proxyRules = append(proxyRules, proxy.Rule{Host: rule.Host, Paths: rule.Paths})
	}

	hosts := proxy.CredentialHosts(proxyCreds)
	for _, host := range proxy.PathHosts(proxyRules) {
		if !slices.Contains(hosts, host) {
			hosts = append(hosts, host)
		}
	}
	return hosts
}

// caBundle returns roots with caPEM appended.
func caBundle(roots, caPEM []byte) []byte {
	return slices.Concat(roots, []byte("\n"), caPEM)
}

// proxyTrustEnv points the clients that ignore the system bundle at it.
func proxyTrustEnv() []string {
	env := make([]string, 0, len(tools.ProxyTrustEnvNames))
	for _, name := range tools.ProxyTrustEnvNames {
		env = append(env, sandbox.EnvEntry(name, tools.SystemCABundlePath))
	}
	return env
}
