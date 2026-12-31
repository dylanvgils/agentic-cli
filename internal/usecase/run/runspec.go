package run

import (
	"fmt"

	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams"
	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// build assembles the sandbox.RunSpec for c, syncing marketplaces; the runtime readies its own host resources in Run.
func (s *Service) build(c runConfig) (sandbox.RunSpec, error) {
	marketplaceMounts, marketplaceNames, err := s.syncToolMarketplaces(c)
	if err != nil {
		return sandbox.RunSpec{}, err
	}

	mounts, err := newMountSet(c, marketplaceMounts)
	if err != nil {
		return sandbox.RunSpec{}, err
	}

	env, err := runEnv(c, mounts, marketplaceNames)
	if err != nil {
		return sandbox.RunSpec{}, err
	}

	return newRunSpec(c, mounts, env), nil
}

// buildWithInstructions wraps build with run id's instructions snapshot and CA bundle; endRun saves the snapshot back.
func (s *Service) buildWithInstructions(id sandbox.RunID, c runConfig) (sandbox.RunSpec, error) {
	content := s.buildInstructions(c)
	instructions, err := s.prepareInstructions(c, id, content)
	if err != nil {
		return sandbox.RunSpec{}, fmt.Errorf("prepare instructions for %s: %w", c.Target.ToolName, err)
	}
	c.Mounts.Instructions = instructions

	if c.Egress.CA, c.Mounts.CABundle, err = s.prepareProxyTrust(c, id); err != nil {
		return sandbox.RunSpec{}, err
	}

	rs, err := s.build(c)
	if err != nil {
		return sandbox.RunSpec{}, err
	}

	rs.RunID = id
	return rs, nil
}

// newRunSpec assembles the RunSpec from the resolved run parts, including the egress policy and the Docker daemon.
func newRunSpec(c runConfig, mounts mountSet, env []string) sandbox.RunSpec {
	user := platform.HostUser()
	return sandbox.RunSpec{
		Image:          c.Target.ImageName,
		ToolHome:       c.Homes.Tool,
		ContainerHome:  c.Homes.Container,
		User:           &user,
		TTY:            iostreams.IsTerminal(),
		Mounts:         mounts.mounts,
		Env:            env,
		Ports:          c.Ports,
		SkipEntrypoint: c.Target.SkipEntrypoint,
		ToolArgs:       precedence.ToolArgs(c.Target.ToolName, c.Target.ToolArgs, c.Target.SkipEntrypoint, c.RC),
		EphemeralDirs:  c.ephemeralDirs(),
		Limits:         c.Limits,
		Credentials:    sandboxCredentials(c.Egress.Credentials),
		Egress: sandbox.EgressPolicy{
			Mode:         c.Egress.Mode,
			Rules:        proxyRules(c),
			Integrations: c.Egress.Integrations,
			CA:           c.Egress.CA,
		},
		Dind: c.Dind,
	}
}
