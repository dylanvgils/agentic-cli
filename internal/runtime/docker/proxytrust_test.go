package docker

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/network/proxy"
	"github.com/stretchr/testify/assert"
)

func Test_proxyHandle_trustArgs(t *testing.T) {
	creds := []proxy.Credential{{Hosts: []string{"api.example.test"}}}

	for _, tc := range []struct {
		name   string
		handle proxyHandle
		want   []string
	}{
		{
			name:   "without credentials adds nothing",
			handle: proxyHandle{ca: testProxyCA},
			want:   nil,
		},
		{
			name: "passes the CA cert to the tool",
			handle: proxyHandle{
				credentials: creds,
				ca:          testProxyCA,
			},
			want: []string{"--env=" + toolimage.ProxyCAEnvName + "=test-ca-cert"},
		},
		{
			name: "path rules pass the CA cert to the tool",
			handle: proxyHandle{
				rules: []proxy.Rule{{Host: "raw.example.test", Paths: []string{"/a"}}},
				ca:    testProxyCA,
			},
			want: []string{"--env=" + toolimage.ProxyCAEnvName + "=test-ca-cert"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			args := tc.handle.trustArgs()

			// Assert
			assert.Equal(t, tc.want, args)
		})
	}
}
