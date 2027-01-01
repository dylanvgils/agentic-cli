package run

import (
	"path/filepath"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/network/credentials"
	"github.com/dylanvgils/agentic-cli/internal/network/proxy"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// proxyRules resolves the proxy's allow rules.
func proxyRules(tool tools.Tool, rc *agenticrc.Config, dindEnabled bool) []sandbox.AllowRule {
	credentialHosts := credentials.Hosts(rc.Run.Proxy.Credentials)
	return precedence.ProxyRules(tool.Runtime.AllowedHosts, credentialHosts, dindEnabled, rc)
}

// proxyIntegrations returns the flag's and rc's proxy integrations when egress goes through the proxy.
func proxyIntegrations(flags precedence.ProxyInput, rc *agenticrc.Config, mode sandbox.EgressMode, caps sandbox.Capabilities) []string {
	if !mode.Enabled() || !caps.EgressViaProxy {
		return nil
	}
	return precedence.ProxyIntegrations(flags, rc)
}

// proxyLogFile returns rs's access-log path in logDir when the proxy is enabled, else "".
func proxyLogFile(rs sandbox.RunSpec, logDir string) string {
	if !rs.ProxyEnabled() {
		return ""
	}
	return filepath.Join(logDir, proxy.LogFileName)
}
