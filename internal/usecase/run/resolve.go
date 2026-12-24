package run

import (
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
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

	project := req.Project.Config
	if err := s.tools.CheckRedefined(project, req.Target.ToolName); err != nil {
		return nil, err
	}
	unapproved, err := s.runTool(req, project)
	if err != nil {
		return nil, err
	}
	// Only the tool's credentials; approval still covers every entry
	req.Project.Config = project.WithCredentialsFor(req.Target.ToolName, unapproved.Runtime.CredentialPresets)

	// Before any prompt, so a run the runtime can't do doesn't waste the user's approvals
	choice, r, err := s.preflight(req)
	if err != nil {
		return nil, err
	}

	// Before anything acts on the project config, which the agent can edit
	if err := agentichome.CheckTrust(req.Project.WorkDir, home, req.Flags.TrustDir, prompter); err != nil {
		return nil, err
	}

	// A run reads its settings only from what this approved
	approved, err := agentichome.CheckSettings(req.Project, home, agenticrc.PhaseRun, prompter)
	if err != nil {
		return nil, err
	}
	rc := approved.Config()
	if req.Tool, err = s.approvedTool(req, rc); err != nil {
		return nil, err
	}
	if req.Target.ImageName, err = s.imageName(req, rc); err != nil {
		return nil, err
	}
	if err := requireSameRuntime(choice, req.Flags, rc); err != nil {
		return nil, err
	}

	if err := s.checkTool(req, approved, prompter); err != nil {
		return nil, err
	}

	c, err := s.approvedRun(req, approved, choice, r)
	if err != nil {
		return nil, err
	}
	return &Plan{
		runner: r,
		config: c,
	}, nil
}

// preflight checks what req's runtime, ports, credentials and image allow, before any prompt; it returns the checked
// runtime choice and its runner.
func (s *Service) preflight(req Request) (runtimeChoice, runner, error) {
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

	// Existence check only, so a missing image errors before any prompt
	if _, err := s.builtImage(req, rc); err != nil {
		return runtimeChoice{}, nil, err
	}
	return choice, r, nil
}

// checkTool offers a due tool update, unless it's a dry run, and creates the tool's host files.
func (s *Service) checkTool(req Request, approved agentichome.Approved, prompter Prompter) error {
	if !req.Flags.DryRun {
		if err := s.offerToolUpdate(req, approved, prompter); err != nil {
			return err
		}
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
		Home:   req.Flags.ToolHome,
		RC:     approved.Config(),
		Layers: approved.Layers(),
		Tool:   req.Target.ToolName,
		Image:  req.Target.ImageName,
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

// CheckProjectDir refuses a working dir Docker can't bind-mount; run it before reading the dir's config.
func CheckProjectDir(dir string) error {
	if sandbox.IsUNCPath(dir) {
		return fmt.Errorf("working directory %q is on a network share; Docker cannot bind-mount UNC paths", dir)
	}
	return nil
}

// approvedRun resolves req against the approved config on choice's runner r, credentials included.
func (s *Service) approvedRun(req Request, approved agentichome.Approved, choice runtimeChoice, r runner) (runConfig, error) {
	c, err := s.resolveRun(req, approved.Config(), choice, r)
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

	return c, nil
}

// resolveRun resolves req against rc on choice's runner r, minus the credentials only a run reads.
func (s *Service) resolveRun(req Request, rc *agenticrc.Config, choice runtimeChoice, r runner) (runConfig, error) {
	flags := req.Flags
	if err := sandbox.CheckEgressIntegrations(flags.Proxy.Integrations); err != nil {
		return runConfig{}, fmt.Errorf("--proxy-integration: %w", err)
	}

	caps := r.Capabilities()

	proxyMode, err := precedence.ProxyMode(flags.Proxy, rc, caps.CredentialsViaProxy)
	if err != nil {
		return runConfig{}, err
	}

	ports, err := precedence.Ports(flags.Ports, rc)
	if err != nil {
		return runConfig{}, err
	}

	// After the tool update, which can rebuild the image
	image, containerHome, err := s.inspectToolImage(req.Target.ImageName)
	if err != nil {
		return runConfig{}, err
	}

	toolMounts := req.Tool.Runtime.Mounts
	mounts, err := resolveMounts(toolMounts, flags, rc, containerHome)
	if err != nil {
		return runConfig{}, err
	}

	limits := precedence.ResourceLimitsFor(flags.Limits, rc)
	integrations := proxyIntegrations(flags.Proxy, rc, proxyMode, caps)
	dind := dindSpec(flags, rc, caps, limits)
	return runConfig{
		Target: req.Target,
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
		Egress: egressConfig{
			Mode:         proxyMode,
			Backend:      choice.backend,
			Integrations: integrations,
		},
		Limits:        limits,
		Dind:          dind,
		Mounts:        mounts,
		EphemeralDirs: ephemeralDirs(req.Tool.Runtime.EphemeralDirs, image, mounts.Base, containerHome),
		Env:           flags.Env,
		Ports:         ports,
		Registry:      flags.Registry,
		DryRun:        flags.DryRun,
	}, nil
}

// resolveMounts resolves the mounts known before the run starts: toolMounts, those of flags and rc, and rc's sandbox dirs.
func resolveMounts(toolMounts []string, flags Flags, rc *agenticrc.Config, containerHome string) (runMounts, error) {
	base, err := precedence.Mounts(toolMounts, flags.Volumes, rc, flags.ToolHome, containerHome)
	if err != nil {
		return runMounts{}, err
	}

	cwd, err := os.Getwd()
	if err != nil {
		return runMounts{}, err
	}
	sandboxDirs, err := sandboxDirMounts(rc.Run.SandboxDirs, cwd, base)
	if err != nil {
		return runMounts{}, err
	}

	return runMounts{
		Base:        base,
		SandboxDirs: sandboxDirs,
	}, nil
}

// ephemeralDirs returns toolDirs plus npm's cache when image has Node.js, without those a mount replaces.
func ephemeralDirs(
	toolDirs []sandbox.EphemeralDir,
	image *docker.ImageInfo,
	mounts []sandbox.Mount,
	containerHome string,
) []sandbox.EphemeralDir {
	dirs := slices.Clone(toolDirs)
	npmCache := tools.NpmCacheDir()
	if image != nil && image.HasLayer(layers.NodeName) && !slices.Contains(dirs, npmCache) {
		dirs = append(dirs, npmCache)
	}

	return slices.DeleteFunc(dirs, func(dir sandbox.EphemeralDir) bool {
		target := sandbox.ExpandTmpfsSpec(dir.Path, containerHome)
		return slices.ContainsFunc(mounts, func(m sandbox.Mount) bool { return m.Target == target })
	})
}

// dindSpec resolves the Docker daemon a run with flags and rc gets on a runtime offering caps; toolLimits are the tool's.
func dindSpec(flags Flags, rc *agenticrc.Config, caps sandbox.Capabilities, toolLimits sandbox.ResourceLimits) sandbox.DindSpec {
	// A runtime without a daemon ignores dind, so its env names and registry hosts stay free
	enabled := caps.Dind && precedence.DindEnabled(flags.Dind, rc)
	limits := precedence.DindResourceLimitsFor(flags.DindLimits, rc, toolLimits)
	return sandbox.DindSpec{
		Enabled: enabled,
		Limits:  limits,
	}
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
