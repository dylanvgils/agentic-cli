package run

import (
	"fmt"

	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/network/certs"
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

	ca, err := newProxyCA(sandboxCredentials(c.Egress.Credentials), c.Egress.Rules)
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

	bundle := caBundle(roots, caPEM)
	path, err := sandbox.WriteRunFile(id, caBundleFileName, bundle)
	if err != nil {
		return "", fmt.Errorf("write CA bundle: %w", err)
	}
	return sandbox.VolumeMount(path, toolimage.SystemCABundlePath, sandbox.VolumeOptions{ReadOnly: true}), nil
}

// systemRoots returns the image's system CA bundle; none in a dry run, which starts no container.
func (s *Service) systemRoots(c runConfig) ([]byte, error) {
	if c.DryRun {
		return nil, nil
	}
	return s.docker.ReadImageFile(c.Target.ImageName, toolimage.SystemCABundlePath)
}

// proxyDecrypts reports whether c's proxy terminates TLS, for credentials or path rules.
func proxyDecrypts(c runConfig) bool {
	if !c.Runtime.Caps.CredentialsViaProxy {
		return false
	}
	if len(c.Egress.Credentials) > 0 {
		return true
	}

	policy := sandbox.EgressPolicy{Rules: c.Egress.Rules}
	return c.Egress.Mode.Enabled() && policy.HasPathRules()
}

// newProxyCA issues a CA scoped to the hosts the proxy decrypts.
func newProxyCA(creds []sandbox.Credential, rules []sandbox.AllowRule) (*sandbox.ProxyCA, error) {
	hosts := sandbox.DecryptedHosts(creds, rules)
	ca, err := certs.NewScopedCA(proxyCAName, hosts)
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
	names := toolimage.ProxyTrustEnvNames()
	env := make([]string, 0, len(names))
	for _, name := range names {
		env = append(env, sandbox.EnvEntry(name, toolimage.SystemCABundlePath))
	}
	return env
}
