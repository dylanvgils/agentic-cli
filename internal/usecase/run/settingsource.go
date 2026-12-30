package run

import (
	"fmt"
	"slices"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
)

// runtimeSource names what picks req's runtime: --runtime, or [run] runtime and the innermost layer setting it.
func runtimeSource(req Request) string {
	if req.Flags.Runtime != "" {
		return "--runtime " + string(req.Flags.Runtime)
	}
	key := fmt.Sprintf("[run] runtime = %q", req.Project.Config.Run.Runtime)
	return layerSource(req.Project.Layers, key, setsRuntime)
}

// proxyBackendSource names what picks req's proxy backend: --proxy-backend, or [run.proxy] backend and the innermost layer
// setting it.
func proxyBackendSource(req Request) string {
	if req.Flags.Proxy.Backend != "" {
		return "--proxy-backend " + req.Flags.Proxy.Backend
	}
	key := fmt.Sprintf("[run.proxy] backend = %q", req.Project.Config.Run.Proxy.Backend)
	return layerSource(req.Project.Layers, key, setsProxyBackend)
}

// proxySource names what asks for the proxy in req: its flag, or the [run.proxy] key and the innermost layer setting it.
func proxySource(req Request) string {
	switch {
	case req.Flags.Proxy.MonitorFlag:
		return "--proxy-monitor"
	case req.Flags.Proxy.ProxyFlag:
		return "--proxy"
	case setsProxyMonitor(req.Project.Config):
		return layerSource(req.Project.Layers, "[run.proxy] mode", setsProxyMonitor)
	default:
		return layerSource(req.Project.Layers, "[run.proxy] enabled", setsProxyEnabled)
	}
}

// dindSource names what asks for the Docker daemon in req: --dind, or [run.dind] enabled and the innermost layer setting it.
func dindSource(req Request) string {
	if req.Flags.Dind.DindFlag {
		return "--dind"
	}
	return layerSource(req.Project.Layers, "[run.dind] enabled", setsDindEnabled)
}

// credentialsSource names the innermost layer that declares proxy credentials.
func credentialsSource(req Request) string {
	return layerSource(req.Project.Layers, "[[run.proxy.credentials]]", setsCredentials)
}

// pathRulesSource names the innermost layer that declares proxy path rules.
func pathRulesSource(req Request) string {
	return layerSource(req.Project.Layers, "[[run.proxy.allowed_paths]]", setsPathRules)
}

// integrationsSource names what sets proxy integrations in req: --proxy-integration, or the innermost layer setting them.
func integrationsSource(req Request) string {
	if len(req.Flags.Proxy.Integrations) > 0 {
		return "--proxy-integration"
	}
	return layerSource(req.Project.Layers, "[run.proxy] integrations", setsIntegrations)
}

// portsSource names what sets ports in req: --port, or [run] ports and the innermost layer setting them.
func portsSource(req Request) string {
	if len(req.Flags.Ports) > 0 {
		return "--port"
	}
	return layerSource(req.Project.Layers, "[run] ports", setsPorts)
}

// layerSource returns key plus the path of the innermost layer where set holds, or key alone when none does.
func layerSource(layers []agenticrc.Layer, key string, set func(*agenticrc.Config) bool) string {
	if path, ok := agenticrc.InnermostLayer(layers, set); ok {
		return key + " in " + path
	}
	return key
}

// setsRuntime reports whether rc sets [run] runtime.
func setsRuntime(rc *agenticrc.Config) bool {
	return rc.Run.Runtime != ""
}

// setsProxyBackend reports whether rc sets [run.proxy] backend.
func setsProxyBackend(rc *agenticrc.Config) bool {
	return rc.Run.Proxy.Backend != ""
}

// setsProxyMonitor reports whether rc sets [run.proxy] mode to monitor.
func setsProxyMonitor(rc *agenticrc.Config) bool {
	return rc.Run.Proxy.Mode == agenticrc.ModeMonitor
}

// setsProxyEnabled reports whether rc sets [run.proxy] enabled.
func setsProxyEnabled(rc *agenticrc.Config) bool {
	return rc.Run.Proxy.Enabled != nil
}

// setsDindEnabled reports whether rc sets [run.dind] enabled.
func setsDindEnabled(rc *agenticrc.Config) bool {
	return rc.Run.Dind.Enabled != nil
}

// setsCredentials reports whether rc declares proxy credentials.
func setsCredentials(rc *agenticrc.Config) bool {
	return len(rc.Run.Proxy.Credentials) > 0
}

// setsPullOnly reports whether rc declares a pull-only registry login.
func setsPullOnly(rc *agenticrc.Config) bool {
	return slices.ContainsFunc(rc.Run.Proxy.Credentials, agenticrc.Credential.PullOnly)
}

// setsPathRules reports whether rc declares proxy path rules.
func setsPathRules(rc *agenticrc.Config) bool {
	return len(rc.Run.Proxy.AllowedPaths) > 0
}

// setsIntegrations reports whether rc sets proxy integrations.
func setsIntegrations(rc *agenticrc.Config) bool {
	return len(rc.Run.Proxy.Integrations) > 0
}

// setsPorts reports whether rc sets [run] ports.
func setsPorts(rc *agenticrc.Config) bool {
	return len(rc.Run.Ports) > 0
}
