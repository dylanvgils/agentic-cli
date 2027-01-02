package run

import (
	"errors"
	"fmt"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/network/credentials"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// Request is an `agentic run` call: what to run, in which project, with which flags.
type Request struct {
	Target Target
	// Tool is filled in by Resolve and PreviewInstructions
	Tool tools.Tool
	// Project is loaded once so the credentials the user approves are the ones the run uses
	Project agenticrc.Project
	Flags   Flags
}

// Flags are a run's command-line settings, before Resolve resolves them against the project config.
type Flags struct {
	ToolHome string
	TrustDir bool
	DryRun   bool
	Registry string
	// Namespace is --namespace; empty defers to the config
	Namespace  string
	Proxy      precedence.ProxyInput
	Dind       precedence.DindInput
	Volumes    []string
	Env        []string
	Ports      []string
	Limits     sandbox.ResourceLimits
	DindLimits sandbox.ResourceLimits
	// Runtime is the --runtime flag; empty defers to the config
	Runtime sandbox.Runtime
}

// Plan is a run Resolve checked and approved; Apply or DryRun starts, runs and ends it.
type Plan struct {
	runner runner
	config runConfig
}

// runtimeChoice is where a run runs and with which proxy backend.
type runtimeChoice struct {
	name sandbox.Runtime
	// backend is "" for the runtime's default
	backend string
}

// Resolve checks and approves the run req asks for, starting nothing.
func (s *Service) Resolve(req Request, prompter Prompter) (*Plan, error) {
	home := req.Flags.ToolHome
	if err := agentichome.CheckTool(home, req.Project, req.Target.ToolName); err != nil {
		return nil, err
	}

	if err := s.tools.CheckRedefined(req.Project.Config, req.Target.ToolName); err != nil {
		return nil, err
	}

	requested, err := s.resolveRequested(req)
	if err != nil {
		return nil, err
	}

	// Before any prompt, so a run the runtime can't do doesn't waste the user's approvals
	choice, r, err := s.preflight(requested)
	if err != nil {
		return nil, err
	}

	// Before anything acts on the project config, which the agent can edit
	if err := agentichome.CheckTrust(requested.Project.WorkDir, home, requested.Flags.TrustDir, prompter); err != nil {
		return nil, err
	}

	// A run reads its settings only from what this approved
	approved, err := agentichome.CheckSettings(requested.Project, home, agenticrc.PhaseRun, prompter)
	if err != nil {
		return nil, err
	}

	final, err := s.resolveFinal(requested, approved)
	if err != nil {
		return nil, err
	}

	if err := requireSameRuntime(choice, final.Flags, approved.Config()); err != nil {
		return nil, err
	}

	if err := s.checkTool(final, approved, prompter); err != nil {
		return nil, err
	}

	c, err := s.approvedRun(final, approved, choice, r)
	if err != nil {
		return nil, err
	}

	return &Plan{
		runner: r,
		config: c,
	}, nil
}

// resolveRequested returns req completed from the unapproved config, only for the checks.
func (s *Service) resolveRequested(req Request) (Request, error) {
	project := req.Project.Config
	tool, err := s.runTool(req, project)
	if err != nil {
		return Request{}, err
	}

	image, err := s.imageName(req, project)
	if err != nil {
		return Request{}, err
	}

	requested := req
	requested.Tool = tool
	requested.Target.ImageName = image
	// Only the credentials the run uses; approval still covers every entry
	requested.Project.Config = withRunCredentials(req, tool)

	return requested, nil
}

// resolveFinal returns requested with the tool and image the approved config gives.
func (s *Service) resolveFinal(requested Request, approved agentichome.Approved) (Request, error) {
	rc := approved.Config()
	tool, err := s.approvedTool(requested, rc)
	if err != nil {
		return Request{}, err
	}

	image, err := s.imageName(requested, rc)
	if err != nil {
		return Request{}, err
	}

	final := requested
	final.Tool = tool
	final.Target.ImageName = image

	return final, nil
}

// withRunCredentials returns req's config with only the credentials a run of tool uses.
func withRunCredentials(req Request, tool tools.Tool) *agenticrc.Config {
	rc := req.Project.Config
	dind := precedence.DindEnabled(req.Flags.Dind, rc)
	scoped := rc.WithCredentialsFor(req.Target.ToolName, tool.Runtime.CredentialPresets)

	return scoped.WithActiveCredentials(dind)
}

// preflight checks req before any prompt and returns its runtime choice and runner.
func (s *Service) preflight(req Request) (runtimeChoice, runner, error) {
	if err := checkHostUser(platform.HostUser(), req.Flags.DryRun); err != nil {
		return runtimeChoice{}, nil, err
	}

	rc := req.Project.Config
	choice := chooseRuntime(req.Flags, rc)
	r, err := s.checkRuntime(req, choice)
	if err != nil {
		return runtimeChoice{}, nil, err
	}
	if err := checkPorts(req); err != nil {
		return runtimeChoice{}, nil, err
	}
	if err := credentials.Check(rc.Run.Proxy.Credentials); err != nil {
		return runtimeChoice{}, nil, err
	}
	if _, err := toolMarketplaces(req.Tool, rc, req.Flags.ToolHome); err != nil {
		return runtimeChoice{}, nil, err
	}

	// Existence check only, so a missing image errors before any prompt
	if _, err := s.builtImage(req, rc); err != nil {
		return runtimeChoice{}, nil, err
	}
	return choice, r, nil
}

// checkTool offers a due tool update and creates the tool's host files for a real run.
func (s *Service) checkTool(req Request, approved agentichome.Approved, prompter Prompter) error {
	if req.Flags.DryRun {
		return nil
	}

	if err := s.offerToolUpdate(req, approved, prompter); err != nil {
		return err
	}

	if err := setupToolState(req.Tool, req.Flags.ToolHome); err != nil {
		return fmt.Errorf("setup %s: %w", req.Target.ToolName, err)
	}

	return nil
}

// offerToolUpdate offers a due tool update and applies it when the user accepts; the rebuild reads the approved config,
// as it can fall back to its guarded custom installs.
func (s *Service) offerToolUpdate(req Request, approved agentichome.Approved, prompter Prompter) error {
	u := ToolUpdate{
		Home:     req.Flags.ToolHome,
		Project:  approved.Project(),
		Tool:     req.Target.ToolName,
		Image:    req.Target.ImageName,
		Registry: req.Flags.Registry,
	}
	return s.toolUpdates.Offer(u, prompter)
}

// runTool returns req's tool from rc's definition, else the one its image records.
func (s *Service) runTool(req Request, rc *agenticrc.Config) (tools.Tool, error) {
	name := req.Target.ToolName
	if t, _, ok := s.tools.Defined(rc, name); ok {
		return t, nil
	}

	image, err := s.builtImage(req, rc)
	if err != nil {
		return tools.Tool{}, err
	}
	return docker.RecordedTool(name, image, req.Flags.ToolHome)
}

// approvedTool returns req's tool from the approved rc, warning about skipped project tools.
func (s *Service) approvedTool(req Request, rc *agenticrc.Config) (tools.Tool, error) {
	if err := s.tools.CheckAllRedefined(rc); err != nil {
		logging.Warnf("project tools skipped: %v", err)
	}

	return s.runTool(req, rc)
}

// imageName returns req's tool image in the namespace from --namespace or rc.
func (s *Service) imageName(req Request, rc *agenticrc.Config) (string, error) {
	namespace := precedence.Namespace(req.Flags.Namespace, rc)
	return s.tools.ProjectImageName(rc, namespace, req.Target.ToolName)
}

// builtImage returns req's tool image in rc's namespace, or an error when it isn't built.
func (s *Service) builtImage(req Request, rc *agenticrc.Config) (*docker.ImageInfo, error) {
	name, err := s.imageName(req, rc)
	if err != nil {
		return nil, err
	}
	return s.requireImage(name, req.Target.ToolName)
}

// CheckProjectDir refuses an unusable or risky workspace; run it before reading its config.
func CheckProjectDir(dir, toolHome string) error {
	if sandbox.IsUNCPath(dir) {
		return fmt.Errorf("working directory %q is on a network share; Docker cannot bind-mount UNC paths", dir)
	}
	return checkWorkspace(dir, toolHome)
}

// approvedRun resolves req against the approved config on choice's runner r, credentials included.
func (s *Service) approvedRun(req Request, approved agentichome.Approved, choice runtimeChoice, r runner) (runConfig, error) {
	c, err := s.resolveRun(req, approved.Config(), choice, r)
	if err != nil {
		return runConfig{}, err
	}

	c.Marketplaces, err = toolMarketplaces(c.Tool, c.RC, c.Homes.Tool)
	if err != nil {
		return runConfig{}, err
	}

	warnChangedTool(c)

	creds, err := s.resolveCredentials(approved, c.Homes.Tool)
	if err != nil {
		return runConfig{}, err
	}
	if len(creds) > 0 && !c.DryRun {
		logging.Infof("injecting credentials for %s", describeInjection(creds))
	}
	warnNotices(creds)
	c.Egress.Credentials = creds

	if !c.DryRun {
		printEgressNotices(req, c)
	}

	return c, nil
}

// resolveRun resolves req against rc on r, without the marketplaces and credentials.
func (s *Service) resolveRun(req Request, rc *agenticrc.Config, choice runtimeChoice, r runner) (runConfig, error) {
	target := req.Target
	flags := req.Flags
	caps := r.Capabilities()
	egress, err := resolveEgress(req, rc, caps)
	if err != nil {
		return runConfig{}, err
	}

	ports, err := precedence.Ports(flags.Ports, rc)
	if err != nil {
		return runConfig{}, err
	}

	// After the tool update, which can rebuild the image
	image, containerHome, err := s.inspectToolImage(target.ImageName)
	if err != nil {
		return runConfig{}, err
	}

	mounts, err := resolveMounts(req, rc, containerHome)
	if err != nil {
		return runConfig{}, err
	}

	limits, dind := resolveLimits(flags, rc, r)
	return runConfig{
		Target: target,
		Tool:   req.Tool,
		RC:     rc,
		Image:  image,
		Runtime: runtimeConfig{
			Name: choice.name,
			Caps: caps,
		},
		Homes: homes{
			Tool:      flags.ToolHome,
			Container: containerHome,
		},
		Egress:   egress,
		Limits:   limits,
		Dind:     dind,
		Mounts:   mounts,
		Env:      precedence.Env(flags.Env, rc),
		ToolArgs: precedence.ToolArgs(target.ToolName, target.ToolArgs, target.SkipEntrypoint, rc),
		Ports:    ports,
		Registry: flags.Registry,
		DryRun:   flags.DryRun,
	}, nil
}

// resolveEgress resolves req's proxy settings against rc on a runtime offering caps.
func resolveEgress(req Request, rc *agenticrc.Config, caps sandbox.Capabilities) (egressConfig, error) {
	flags := req.Flags.Proxy
	if err := sandbox.CheckEgressIntegrations(flags.Integrations); err != nil {
		return egressConfig{}, fmt.Errorf("--proxy-integration: %w", err)
	}

	mode, err := precedence.ProxyMode(flags, rc, caps.CredentialsViaProxy)
	if err != nil {
		return egressConfig{}, err
	}

	dindEnabled := precedence.DindEnabled(req.Flags.Dind, rc)
	return egressConfig{
		Mode:         mode,
		Rules:        proxyRules(req.Tool, rc, dindEnabled),
		Integrations: proxyIntegrations(flags, rc, mode, caps),
	}, nil
}

// resolveMounts resolves the tool's, the flags' and rc's mounts, and rc's sandbox dirs.
func resolveMounts(req Request, rc *agenticrc.Config, containerHome string) (runMounts, error) {
	flags := req.Flags
	base, err := precedence.Mounts(req.Tool.Runtime.Mounts, flags.Volumes, rc, flags.ToolHome, containerHome)
	if err != nil {
		return runMounts{}, err
	}

	dirs, err := sandboxDirMounts(rc.Run.SandboxDirs, base)
	if err != nil {
		return runMounts{}, err
	}

	if precedence.SandboxDirsStorage(rc) == agenticrc.StorageDisk {
		dirs = onDisks(dirs)
	}

	return runMounts{
		Base:        base,
		SandboxDirs: dirs,
	}, nil
}

// inspectToolImage returns the tool image and its container home, "/root" when the image isn't built.
func (s *Service) inspectToolImage(name string) (*docker.ImageInfo, string, error) {
	image, err := s.docker.InspectImage(name)
	if err != nil {
		return nil, "", fmt.Errorf("inspect %s: %w", name, err)
	}
	if image == nil {
		return nil, "/root", nil
	}
	return image, image.ContainerHome, nil
}

// chooseRuntime picks a run's runtime and proxy backend: the flags, then rc, then Docker and its default backend.
func chooseRuntime(flags Flags, rc *agenticrc.Config) runtimeChoice {
	return runtimeChoice{
		name:    precedence.Runtime(flags.Runtime, rc),
		backend: precedence.ProxyBackend(flags.Proxy, rc),
	}
}

// warnChangedTool warns when c's image was built from another definition of its tool.
func warnChangedTool(c runConfig) {
	if c.Image == nil || c.Image.DefinitionHash == c.Tool.DefinitionHash {
		return
	}
	name := c.Tool.Name
	logging.Warnf("%s changed since it was built: run agentic build %s", name, name)
}

// requireSameRuntime refuses an approved config that picks another runtime or backend than the checked one, so the run
// never skips the checks that ran before the prompts.
func requireSameRuntime(checked runtimeChoice, flags Flags, approved *agenticrc.Config) error {
	if chooseRuntime(flags, approved) != checked {
		return errors.New("the approved config picks a different runtime than the one checked")
	}
	return nil
}
