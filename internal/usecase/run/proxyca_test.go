package run

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
	"os"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/network/credentials"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_Service_prepareProxyTrust(t *testing.T) {
	viaProxy := sandbox.Capabilities{Isolation: sandbox.Isolation{CredentialsViaProxy: true}}
	creds := []credentials.Resolved{{Hosts: []string{"api.example.test"}, Env: []string{"EXAMPLE_API_KEY"}}}

	for _, tc := range []struct {
		name      string
		creds     []credentials.Resolved
		image     *docker.ImageInfo
		dryRun    bool
		readErr   error
		wantRoots string
		wantCA    bool
		wantErr   string
	}{
		{
			name: "nothing when the proxy doesn't decrypt",
		},
		{
			name:      "credentials get a CA and a bundle over the system one",
			creds:     creds,
			wantCA:    true,
			wantRoots: "test-roots",
		},
		{
			name:   "a dry run reads no roots, as it starts no container",
			creds:  creds,
			dryRun: true,
			wantCA: true,
		},
		{
			name:    "an image without the trust label is refused",
			creds:   creds,
			image:   &docker.ImageInfo{},
			wantErr: "agentic update claude",
		},
		{
			name:    "an unreadable system bundle fails the run",
			creds:   creds,
			readErr: errors.New("stub: no bundle"),
			wantErr: "stub: no bundle",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			stubRunTempDir(t)
			c := newTestRunConfig(t)
			c.Runtime.Caps = viaProxy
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

func Test_proxyDecrypts(t *testing.T) {
	viaProxy := sandbox.Capabilities{
		Features:  sandbox.Features{PathRules: true},
		Isolation: sandbox.Isolation{CredentialsViaProxy: true},
	}
	creds := []credentials.Resolved{{Hosts: []string{"api.example.test"}}}
	paths := []agenticrc.AllowedPath{{
		Host:  "raw.example.test",
		Paths: []string{"/org/**"},
	}}

	for _, tc := range []struct {
		name  string
		caps  sandbox.Capabilities
		mode  sandbox.EgressMode
		creds []credentials.Resolved
		paths []agenticrc.AllowedPath
		want  bool
	}{
		{
			name: "nothing to decrypt",
			caps: viaProxy,
			mode: sandbox.EgressEnforce,
		},
		{
			name:  "credentials",
			caps:  viaProxy,
			mode:  sandbox.EgressEnforce,
			creds: creds,
			want:  true,
		},
		{
			name:  "credentials the runtime injects itself",
			mode:  sandbox.EgressEnforce,
			creds: creds,
		},
		{
			name:  "path rules",
			caps:  viaProxy,
			mode:  sandbox.EgressEnforce,
			paths: paths,
			want:  true,
		},
		{
			name:  "path rules with egress off",
			caps:  viaProxy,
			paths: paths,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			c := newTestRunConfig(t)
			c.Runtime.Caps = tc.caps
			c.Egress.Mode = tc.mode
			c.Egress.Credentials = tc.creds
			c.RC.Run.Proxy.AllowedPaths = tc.paths

			// Act
			decrypts := proxyDecrypts(c)

			// Assert
			assert.Equal(t, tc.want, decrypts)
		})
	}
}

func Test_decryptedHosts(t *testing.T) {
	// Arrange
	creds := []sandbox.Credential{{Hosts: []string{"api.example.test"}}}
	rules := []sandbox.AllowRule{
		{
			Host:  "api.example.test",
			Paths: []string{"/v1/**"},
		},
		{
			Host:  "raw.example.test",
			Paths: []string{"/org/**"},
		},
	}

	// Act
	hosts := decryptedHosts(creds, rules)

	// Assert
	assert.Equal(t, []string{"api.example.test", "raw.example.test"}, hosts)
}

func Test_newProxyCA(t *testing.T) {
	// Act
	ca, err := newProxyCA([]sandbox.Credential{{Hosts: []string{"api.example.test"}}}, nil)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []string{"api.example.test"}, parseCert(t, ca.CertPEM).PermittedDNSDomains)
}

func Test_checkProxyTrustEnv(t *testing.T) {
	for _, tc := range []struct {
		name    string
		entry   string
		wantErr string
	}{
		{
			name:    "refuses a trust var",
			entry:   "SSL_CERT_FILE=/certs/example.pem",
			wantErr: `--env: "SSL_CERT_FILE" is set by agentic when the proxy decrypts TLS`,
		},
		{
			name:    "refuses a bare trust var",
			entry:   "NODE_EXTRA_CA_CERTS",
			wantErr: `--env: "NODE_EXTRA_CA_CERTS" is set by agentic when the proxy decrypts TLS`,
		},
		{
			name:  "allows other vars",
			entry: "EXAMPLE=value",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			err := checkProxyTrustEnv([]string{tc.entry})

			// Assert
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.EqualError(t, err, tc.wantErr)
		})
	}
}

func Test_proxyTrustEnv(t *testing.T) {
	// Act
	env := proxyTrustEnv()

	// Assert
	assert.Equal(t, []string{
		"SSL_CERT_FILE=" + tools.SystemCABundlePath,
		"CURL_CA_BUNDLE=" + tools.SystemCABundlePath,
		"GIT_SSL_CAINFO=" + tools.SystemCABundlePath,
		"REQUESTS_CA_BUNDLE=" + tools.SystemCABundlePath,
		"NODE_EXTRA_CA_CERTS=" + tools.SystemCABundlePath,
	}, env)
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
