package docker

import (
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// trustArgs passes the proxy CA cert for the entrypoint's Java trust store; nil when the proxy doesn't decrypt.
func (h proxyHandle) trustArgs() []string {
	if !h.decrypts() {
		return nil
	}

	return []string{sandbox.EnvArg(toolimage.ProxyCAEnvName, string(h.ca.CertPEM))}
}
