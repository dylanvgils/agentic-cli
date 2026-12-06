package dind

import (
	"crypto/x509"
	"fmt"
	"path/filepath"

	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
	"github.com/dylanvgils/agentic-cli/internal/network/certs"
)

// WriteCerts generates a throwaway CA plus a server and client cert under dir; the CA key never touches disk.
func WriteCerts(dir string, serverNames []string) error {
	ca, err := certs.NewCA("agentic dind CA")
	if err != nil {
		return err
	}

	server, err := ca.IssueLeaf("agentic dind server", x509.ExtKeyUsageServerAuth, serverNames)
	if err != nil {
		return err
	}

	client, err := ca.IssueLeaf("agentic dind client", x509.ExtKeyUsageClientAuth, nil)
	if err != nil {
		return err
	}

	serverDir := filepath.Join(dir, ServerCertSubdir)
	if err := writeCertDir(serverDir, ca, server); err != nil {
		return err
	}
	clientDir := filepath.Join(dir, ClientCertSubdir)
	return writeCertDir(clientDir, ca, client)
}

// writeCertDir writes ca.pem, cert.pem and key.pem. Files are world-readable for the sidecar's
// user; the 0700 run dir keeps other host users out.
func writeCertDir(dir string, ca certs.CA, leaf certs.KeyPair) error {
	if err := hostfs.Shared.MkdirAll(dir); err != nil {
		return fmt.Errorf("create cert dir: %w", err)
	}

	keyPEM, err := leaf.KeyPEM()
	if err != nil {
		return err
	}

	files := map[string][]byte{
		"ca.pem":   ca.CertPEM(),
		"cert.pem": leaf.CertPEM(),
		"key.pem":  keyPEM,
	}
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := hostfs.Shared.WriteFile(path, content); err != nil {
			return fmt.Errorf("write %s: %w", name, err)
		}
	}

	return nil
}
