package docker

import (
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// trustArgs passes the proxy CA cert to the tool, whose entrypoint adds it to a CA bundle; nil when the proxy doesn't decrypt.
func (h proxyHandle) trustArgs() []string {
	if !h.decrypts() {
		return nil
	}

	caPEM := string(h.caPEM)
	if caPEM == "" {
		caPEM = dryRunCAPlaceholder
	}
	return []string{sandbox.EnvArg(tools.ProxyCAEnvName, caPEM)}
}
