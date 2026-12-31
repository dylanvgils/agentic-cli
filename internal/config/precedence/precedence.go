// Package precedence puts CLI flags on top of the merged config to give each run setting its effective value.
package precedence

import (
	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
)

// Namespace returns the active image namespace: flagVal > rc.Namespace > agenticrc.DefaultNamespace.
func Namespace(flagVal string, rc *agenticrc.Config) string {
	if flagVal != "" {
		return flagVal
	}
	if rc != nil && rc.Namespace != "" {
		return rc.Namespace
	}
	return agenticrc.DefaultNamespace
}

// Registry returns the active registry: flagVal > agentic.json's registry field (loaded from homeDir).
func Registry(flagVal, homeDir string) (string, error) {
	if flagVal != "" {
		return flagVal, nil
	}

	cfg, err := agentichome.LoadConfig(homeDir)
	if err != nil {
		return "", err
	}

	return cfg.Registry, nil
}

// DockerContext returns the active Docker context: rc.DockerContext > agentic.json's docker_context; empty if neither is set, letting the docker CLI's own resolution apply.
func DockerContext(rc *agenticrc.Config, homeDir string) (string, error) {
	if rc != nil && rc.DockerContext != "" {
		return rc.DockerContext, nil
	}

	cfg, err := agentichome.LoadConfig(homeDir)
	if err != nil {
		return "", err
	}

	return cfg.DockerContext, nil
}

// setTrue reports whether an optional setting is set to true.
func setTrue(p *bool) bool {
	return p != nil && *p
}

// setFalse reports whether an optional setting is set to false.
func setFalse(p *bool) bool {
	return p != nil && !*p
}
