package run

import (
	"crypto/x509"
	"encoding/pem"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/network/certs"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_newProxyCA(t *testing.T) {
	// Arrange
	rs := sandbox.RunSpec{Credentials: []sandbox.Credential{{Hosts: []string{"api.example.test"}}}}

	// Act
	ca, err := newProxyCA(rs)

	// Assert
	require.NoError(t, err)
	loaded, err := certs.LoadCA(ca.CertPEM, ca.KeyPEM)
	require.NoError(t, err)
	assert.True(t, loaded.Scoped(), "its key can't impersonate other hosts")
	assert.Equal(t, []string{"api.example.test"}, parseCert(t, ca.CertPEM).PermittedDNSDomains)
}

func Test_decryptedHosts(t *testing.T) {
	for _, tc := range []struct {
		name  string
		creds []sandbox.Credential
		rules []sandbox.AllowRule
		want  []string
	}{
		{
			name:  "credential hosts, normalized",
			creds: []sandbox.Credential{{Hosts: []string{"API.example.test."}}},
			want:  []string{"api.example.test"},
		},
		{
			name: "path rule hosts, not whole hosts",
			rules: []sandbox.AllowRule{
				{
					Host:  "raw.example.test",
					Paths: []string{"/org/**"},
				},
				{Host: "whole.example.test"},
			},
			want: []string{"raw.example.test"},
		},
		{
			name:  "both, without duplicates",
			creds: []sandbox.Credential{{Hosts: []string{"api.example.test"}}},
			rules: []sandbox.AllowRule{{
				Host:  "api.example.test",
				Paths: []string{"/v1/**"},
			}},
			want: []string{"api.example.test"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			rs := sandbox.RunSpec{
				Credentials: tc.creds,
				Egress:      sandbox.EgressPolicy{Rules: tc.rules},
			}

			// Act
			hosts := decryptedHosts(rs)

			// Assert
			assert.Equal(t, tc.want, hosts)
		})
	}
}

// parseCert parses the first cert in certPEM.
func parseCert(t *testing.T, certPEM []byte) *x509.Certificate {
	t.Helper()
	block, _ := pem.Decode(certPEM)
	require.NotNil(t, block)
	cert, err := x509.ParseCertificate(block.Bytes)
	require.NoError(t, err)
	return cert
}
