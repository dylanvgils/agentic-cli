package docker

import (
	"os"

	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// startSidecars creates rs's network, starts its enabled proxy and dind and returns the tool's args.
func (c *Client) startSidecars(rs toolRun, interrupt <-chan os.Signal) ([]string, error) {
	if err := c.createRunNetwork(rs); err != nil {
		return nil, err
	}

	var args []string
	var logins []sandbox.RegistryLogin
	if rs.ProxyEnabled() {
		h, err := c.launchProxy(rs, interrupt)
		if err != nil {
			return nil, err
		}

		args = append(args, h.toolEnvArgs(rs.Dind.Enabled)...)
		logins = h.logins
	}

	if rs.Dind.Enabled {
		h, err := c.startDind(rs, logins, interrupt)
		if err != nil {
			return nil, err
		}

		args = append(args, h.toolArgs()...)
	}

	return args, nil
}
