package run

import (
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/network/proxy"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
)

func Test_proxyRules(t *testing.T) {
	rc := &agenticrc.Config{}
	rc.Run.Proxy.AllowedPaths = []agenticrc.AllowedPath{{Host: "raw.example.test", Paths: []string{"/a"}}}
	rc.Run.Proxy.Credentials = []agenticrc.Credential{
		{Hosts: []string{"cred.example.test"}, Header: "Authorization", Secret: "/example/token"},
	}
	tool := tools.Tool{Runtime: tools.Runtime{AllowedHosts: []string{"api.example.test"}}}

	t.Run("a runtime with path rules keeps the paths", func(t *testing.T) {
		// Arrange
		caps := sandbox.Capabilities{Features: sandbox.Features{PathRules: true}}

		// Act
		rules := proxyRules(tool, rc, false, caps)

		// Assert
		assert.Equal(t, []sandbox.AllowRule{
			{Host: "api.example.test"},
			{Host: "cred.example.test"},
			{Host: "raw.example.test", Paths: []string{"/a"}},
		}, rules)
	})

	t.Run("a runtime without path rules allows their hosts whole", func(t *testing.T) {
		// Act
		rules := proxyRules(tool, rc, false, sandbox.Capabilities{})

		// Assert
		assert.Equal(t, []sandbox.AllowRule{
			{Host: "api.example.test"},
			{Host: "cred.example.test"},
			{Host: "raw.example.test"},
		}, rules)
	})
}

func Test_proxyIntegrations(t *testing.T) {
	rc := &agenticrc.Config{}
	flags := precedence.ProxyInput{Integrations: []string{"maven"}}

	viaProxy := sandbox.Capabilities{Isolation: sandbox.Isolation{EgressViaProxy: true}}

	for _, tc := range []struct {
		name string
		mode sandbox.EgressMode
		caps sandbox.Capabilities
		want []string
	}{
		{
			name: "returns them with the proxy on a runtime routing egress through it",
			mode: sandbox.EgressEnforce,
			caps: viaProxy,
			want: []string{"maven"},
		},
		{
			name: "none without the proxy",
			mode: sandbox.EgressOff,
			caps: viaProxy,
		},
		{
			name: "none on a runtime filtering the network itself",
			mode: sandbox.EgressEnforce,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			integrations := proxyIntegrations(flags, rc, tc.mode, tc.caps)

			// Assert
			assert.Equal(t, tc.want, integrations)
		})
	}
}

func Test_proxyLogFile(t *testing.T) {
	for _, tc := range []struct {
		name string
		mode sandbox.EgressMode
		want string
	}{
		{
			name: "names the proxy log in the log dir",
			mode: sandbox.EgressEnforce,
			want: filepath.Join("/example.test/logs", proxy.LogFileName),
		},
		{
			name: "empty without the proxy",
			mode: sandbox.EgressOff,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			rs := sandbox.RunSpec{Egress: sandbox.EgressPolicy{Mode: tc.mode}}

			// Act
			file := proxyLogFile(rs, "/example.test/logs")

			// Assert
			assert.Equal(t, tc.want, file)
		})
	}
}
