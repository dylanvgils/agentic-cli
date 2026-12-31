package run

import (
	"fmt"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams"
	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// build creates run id's files and assembles c's RunSpec with them.
func (s *Service) build(id sandbox.RunID, c runConfig) (sandbox.RunSpec, error) {
	files, err := s.createRunFiles(id, c)
	if err != nil {
		return sandbox.RunSpec{}, err
	}

	rs, err := s.buildSpec(c, files)
	if err != nil {
		return sandbox.RunSpec{}, err
	}

	rs.RunID = id
	return rs, nil
}

// createRunFiles creates c's instructions snapshot and CA bundle in run id's temp dir.
func (s *Service) createRunFiles(id sandbox.RunID, c runConfig) (runFiles, error) {
	content := s.buildInstructions(c)
	instructions, err := s.prepareInstructions(c, id, content)
	if err != nil {
		return runFiles{}, fmt.Errorf("prepare instructions for %s: %w", c.Target.ToolName, err)
	}

	ca, caBundle, err := s.prepareProxyTrust(c, id)
	if err != nil {
		return runFiles{}, err
	}

	return runFiles{
		Instructions: instructions,
		CABundle:     caBundle,
		CA:           ca,
	}, nil
}

// buildSpec syncs c's marketplaces and assembles its RunSpec with files.
func (s *Service) buildSpec(c runConfig, files runFiles) (sandbox.RunSpec, error) {
	marketplaceMounts, marketplaceNames, err := s.syncToolMarketplaces(c)
	if err != nil {
		return sandbox.RunSpec{}, err
	}

	mounts, err := newMountSet(c, files, marketplaceMounts)
	if err != nil {
		return sandbox.RunSpec{}, err
	}

	env, err := runEnv(c, files, mounts, marketplaceNames)
	if err != nil {
		return sandbox.RunSpec{}, err
	}

	return newRunSpec(c, files, mounts, env), nil
}

// newRunSpec assembles the RunSpec from the resolved run parts, including the egress policy and the Docker daemon.
func newRunSpec(c runConfig, files runFiles, mounts mountSet, env []string) sandbox.RunSpec {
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
		ToolArgs:       c.ToolArgs,
		EphemeralDirs:  c.ephemeralDirs(),
		Limits:         c.Limits,
		Credentials:    sandboxCredentials(c.Egress.Credentials),
		Egress: sandbox.EgressPolicy{
			Mode:         c.Egress.Mode,
			Rules:        c.Egress.Rules,
			Integrations: c.Egress.Integrations,
			CA:           files.CA,
		},
		Dind: c.Dind,
	}
}
