package run

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
	"os"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/network/certs"
	"github.com/dylanvgils/agentic-cli/internal/network/credentials"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_Service_prepareProxyTrust(t *testing.T) {
	stubRunTempDir(t)
	viaProxy := sandbox.Capabilities{Isolation: sandbox.Isolation{CredentialsViaProxy: true}}
	creds := []credentials.Resolved{{Hosts: []string{"api.example.test"}, Env: []string{"EXAMPLE_API_KEY"}}}

	for _, tc := range []struct {
		name      string
		caps      sandbox.Capabilities
		creds     []credentials.Resolved
		image     *docker.ImageInfo
		dryRun    bool
		readErr   error
		wantRoots string
		wantCA    bool
		wantErr   string
	}{
		{
			name: "nothing without decryption",
			caps: viaProxy,
		},
		{
			name:  "nothing when the runtime injects credentials itself",
			creds: creds,
		},
		{
			name:      "credentials get a CA and a bundle over the system one",
			caps:      viaProxy,
			creds:     creds,
			wantCA:    true,
			wantRoots: "test-roots",
		},
		{
			name:   "a dry run reads no roots, as it starts no container",
			caps:   viaProxy,
			creds:  creds,
			dryRun: true,
			wantCA: true,
		},
		{
			name:    "an image without the trust label is refused",
			caps:    viaProxy,
			creds:   creds,
			image:   &docker.ImageInfo{},
			wantErr: "agentic update claude",
		},
		{
			name:    "an unreadable system bundle fails the run",
			caps:    viaProxy,
			creds:   creds,
			readErr: errors.New("stub: no bundle"),
			wantErr: "stub: no bundle",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			c := newTestRunConfig(t)
			c.Runtime.Caps = tc.caps
			c.Egress.Mode = sandbox.EgressEnforce
			c.Egress.Credentials = tc.creds
			c.Image = tc.image
			c.DryRun = tc.dryRun
			d := &fakeDocker{readImageFile: func(image, path string) ([]byte, error) {
				assert.False(t, tc.dryRun, "a dry run starts no container")
				assert.Equal(t, "agentic-claude", image)
				assert.Equal(t, tools.SystemCABundlePath, path)
				return []byte("test-roots"), tc.readErr
			}}

			// Act
			ca, mount, err := newTestService(d, nil).prepareProxyTrust(c, testRunID)

			// Assert
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			if !tc.wantCA {
				assert.Nil(t, ca)
				assert.Empty(t, mount)
				return
			}
			loaded, err := certs.LoadCA(ca.CertPEM, ca.KeyPEM)
			require.NoError(t, err)
			assert.True(t, loaded.Scoped())
			parsed, err := sandbox.ParseMount(mount, c.Homes.Tool, c.Homes.Container)
			require.NoError(t, err)
			assert.Equal(t, tools.SystemCABundlePath, parsed.Target)
			assert.True(t, parsed.ReadOnly)
			bundle, err := os.ReadFile(parsed.Source)
			require.NoError(t, err)
			assert.Equal(t, tc.wantRoots+"\n"+string(ca.CertPEM), string(bundle))
		})
	}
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
			// Act
			hosts := decryptedHosts(tc.creds, tc.rules)

			// Assert
			assert.Equal(t, tc.want, hosts)
		})
	}
}

func Test_newProxyCA(t *testing.T) {
	// Act
	ca, err := newProxyCA([]sandbox.Credential{{Hosts: []string{"api.example.test"}}}, nil)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []string{"api.example.test"}, parseCert(t, ca.CertPEM).PermittedDNSDomains)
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
