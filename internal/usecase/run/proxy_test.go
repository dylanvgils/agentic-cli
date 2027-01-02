package run

import (
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/network/proxy"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
)

func Test_proxyRules(t *testing.T) {
	// Arrange
	rc := &agenticrc.Config{}
	rc.Run.Proxy.AllowedPaths = []agenticrc.AllowedPath{{Host: "raw.example.test", Paths: []string{"/a"}}}
	rc.Run.Proxy.Credentials = []agenticrc.Credential{
		{Hosts: []string{"cred.example.test"}, Header: "Authorization", Secret: "/example/token"},
	}
	tool := tools.Tool{Runtime: tools.Runtime{AllowedHosts: []string{"api.example.test"}}}

	// Act
	rules := proxyRules(tool, rc, false)

	// Assert
	assert.Equal(t, []sandbox.AllowRule{
		{Host: "api.example.test"},
		{Host: "cred.example.test"},
		{Host: "raw.example.test", Paths: []string{"/a"}},
	}, rules)
}

func Test_printEgressNotices(t *testing.T) {
	java := &docker.ImageInfo{Base: "java@21"}
	viaProxy := sandbox.Capabilities{Isolation: sandbox.Isolation{EgressViaProxy: true}}
	javaNotice := "agentic: Maven and Gradle ignore the egress proxy, so their downloads fail unless you list them in " +
		"[run.proxy] integrations\n"

	for _, tc := range []struct {
		name         string
		mode         sandbox.EgressMode
		image        *docker.ImageInfo
		caps         sandbox.Capabilities
		integrations []string
		skip         bool
		want         string
	}{
		{
			name:  "says what opened the network",
			image: java,
			caps:  viaProxy,
			want:  "agentic: the network is open, as the egress proxy is off (--no-proxy)\n",
		},
		{
			name:  "java without integrations",
			mode:  sandbox.EgressEnforce,
			image: java,
			caps:  viaProxy,
			want:  javaNotice,
		},
		{
			name:         "java with an integration is silent",
			mode:         sandbox.EgressEnforce,
			image:        java,
			caps:         viaProxy,
			integrations: []string{"maven"},
		},
		{
			name:  "java without the entrypoint is silent",
			mode:  sandbox.EgressEnforce,
			image: java,
			caps:  viaProxy,
			skip:  true,
		},
		{
			name:  "java behind msb's own rules is silent",
			mode:  sandbox.EgressEnforce,
			image: java,
		},
		{
			name:  "an image without java is silent",
			mode:  sandbox.EgressEnforce,
			image: &docker.ImageInfo{},
			caps:  viaProxy,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			logs := iostreamstest.StubErr(t)
			req := Request{Flags: Flags{Proxy: precedence.ProxyInput{NoProxy: true}}}
			c := runConfig{
				Target:  Target{SkipEntrypoint: tc.skip},
				Image:   tc.image,
				Runtime: runtimeConfig{Caps: tc.caps},
				Egress: egressConfig{
					Mode:         tc.mode,
					Integrations: tc.integrations,
				},
			}

			// Act
			printEgressNotices(req, c)

			// Assert
			assert.Equal(t, tc.want, logs.String())
		})
	}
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
