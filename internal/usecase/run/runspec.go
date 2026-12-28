// Package run builds the sandbox.RunSpec for `agentic run`, syncing marketplaces and assembling resolved volumes, env vars, and resource limits.
package run

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/marketplace"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/git"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/network/credentials"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// Service builds RunSpecs and run-time instructions for `agentic run`.
type Service struct {
	docker       Docker
	microsandbox Microsandbox
	tools        *tools.Registry
	// syncMarketplaces clones or updates marketplaces with git; tests swap it so they need no network
	syncMarketplaces func(entries []marketplace.Entry, dirFor func(marketplace.Entry) string) ([]marketplace.Result, error)
	toolUpdates      ToolUpdates
	sidecarImages    SidecarImages
	watchdog         Watchdog
	commandLog       CommandLog
	secrets          credentials.Store
}

// Target identifies the tool and image a RunSpec is being built for.
type Target struct {
	ToolName       string
	ImageName      string
	SkipEntrypoint bool
	// ToolArgs are the command line's args after the tool name
	ToolArgs []string
}

// runConfig is a run resolved against its approved config: what building the RunSpec and the instructions read.
type runConfig struct {
	Target Target
	Tool   tools.Tool
	RC     *agenticrc.Config
	Image  *docker.ImageInfo // the tool image, nil when it isn't built

	Runtime runtimeConfig
	Homes   homes
	Egress  egressConfig
	Limits  sandbox.ResourceLimits // the tool's, resolved against the config
	Dind    sandbox.DindSpec       // Limits resolved against the tool's

	Mounts       runMounts
	Marketplaces []precedence.Marketplace // the tool's, from agentic.json and the config
	Env          []string                 // extra env from the flags; precedence.Env merges the config's
	Ports        []sandbox.PortMapping

	Registry string
	DryRun   bool
}

// runtimeConfig is where the run executes and what that runtime offers.
type runtimeConfig struct {
	Name sandbox.Runtime // empty means Docker
	Caps sandbox.Capabilities
}

// homes are the tool home on the host and the home inside the container.
type homes struct {
	Tool      string
	Container string
}

// runMounts are the mounts a run adds to the tool's own.
type runMounts struct {
	Base         []sandbox.Mount // the tool's own, the flags' and the config's
	SandboxDirs  []sandbox.Mount // the volumes for sandbox_dirs
	Instructions string          // the instructions snapshot, empty when disabled
	CABundle     string          // the system CA bundle with the proxy CA, empty when the proxy doesn't decrypt
}

// egressConfig is how the run's egress is controlled.
type egressConfig struct {
	Mode         sandbox.EgressMode
	Backend      string // empty means the runtime's default
	Integrations []string
	Credentials  []credentials.Resolved
	CA           *sandbox.ProxyCA // set when the proxy decrypts
}

// ephemeralDirs returns the tool's dirs and npm's cache, minus those a mount replaces.
func (c runConfig) ephemeralDirs() []sandbox.EphemeralDir {
	dirs := slices.Clone(c.Tool.Runtime.EphemeralDirs)
	npmCache := tools.NpmCacheDir()
	if c.hasNode() && !slices.Contains(dirs, npmCache) && !c.isInMount(npmCache) {
		dirs = append(dirs, npmCache)
	}
	return slices.DeleteFunc(dirs, c.isMounted)
}

// hasNode reports whether the tool image has Node.js.
func (c runConfig) hasNode() bool {
	return c.Image != nil && c.Image.HasLayer(layers.NodeName)
}

// isMounted reports whether one of the run's own mounts is at dir.
func (c runConfig) isMounted(dir sandbox.EphemeralDir) bool {
	target := sandbox.ExpandTmpfsSpec(dir.Path, c.Homes.Container)
	return hasTarget(c.Mounts.Base, target)
}

// isInMount reports whether dir is below one of the run's own mounts.
func (c runConfig) isInMount(dir sandbox.EphemeralDir) bool {
	target := sandbox.ExpandTmpfsSpec(dir.Path, c.Homes.Container)
	return slices.ContainsFunc(c.Mounts.Base, func(m sandbox.Mount) bool {
		return strings.HasPrefix(target, path.Clean(m.Target)+"/")
	})
}

// New returns a Service running with deps.
func New(deps Deps) *Service {
	return &Service{
		docker:           deps.Docker,
		microsandbox:     deps.Microsandbox,
		tools:            deps.Tools,
		syncMarketplaces: marketplace.NewSyncer(git.New()).Sync,
		toolUpdates:      deps.ToolUpdates,
		sidecarImages:    deps.SidecarImages,
		watchdog:         deps.Watchdog,
		commandLog:       deps.CommandLog,
		secrets:          deps.Secrets,
	}
}

// ToolNeedsMarketplaceSync reports whether a run of tool syncs marketplaces.
func (s *Service) ToolNeedsMarketplaceSync(toolConfig tools.Tool, rc *agenticrc.Config, tool, toolHome string) bool {
	marketplaces, err := toolMarketplaces(toolConfig, rc, tool, toolHome)
	return err == nil && len(marketplaces) > 0
}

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

// syncToolMarketplaces syncs the marketplaces c's tool configures and returns each mount spec plus name.
func (s *Service) syncToolMarketplaces(c runConfig) (mounts, names []string, err error) {
	tool := c.Target.ToolName
	if len(c.Marketplaces) == 0 {
		return nil, nil, nil
	}

	baseDir := filepath.Join(c.Homes.Tool, agentichome.MarketplacesDirName)
	entries := marketplaceEntries(c.Marketplaces)
	results, err := s.syncMarketplaces(entries, func(e marketplace.Entry) string {
		cloneDir := marketplace.CloneDirName(e.URL)
		return filepath.Join(baseDir, cloneDir)
	})
	if err != nil {
		return nil, nil, fmt.Errorf("sync marketplaces for %s: %w", tool, err)
	}

	mounts, names = toolMarketplaceMounts(results)
	recordMarketplaceUsage(baseDir, results, agentichome.ConfigFile(c.Homes.Tool))
	return mounts, names, nil
}

// toolMarketplaces returns tool's marketplaces, none if it doesn't support them.
func toolMarketplaces(
	toolConfig tools.Tool,
	rc *agenticrc.Config,
	tool, toolHome string,
) ([]precedence.Marketplace, error) {
	if !toolConfig.SupportsMarketplaces() {
		return nil, nil
	}

	cfg, err := agentichome.LoadConfig(toolHome)
	if err != nil {
		return nil, err
	}
	return precedence.Marketplaces(cfg.Marketplaces, rc, tool)
}

// runEnv resolves the tool's env, refusing managed names, checks the credentials and adds the trust and marketplace vars.
func runEnv(c runConfig, mounts mountSet, marketplaceNames []string) ([]string, error) {
	env := precedence.Env(c.Env, c.RC)
	proxyEnabled := c.Egress.Mode.Enabled()
	if err := validateEnv(env, proxyEnabled, c.Dind.Enabled, c.Egress.Integrations); err != nil {
		return nil, err
	}

	if err := credentialSetup(c, mounts, env); err != nil {
		return nil, err
	}

	if c.Egress.CA != nil {
		if err := checkProxyTrustEnv(env); err != nil {
			return nil, err
		}
		env = append(env, proxyTrustEnv()...)
	}

	// Tells entrypoint.sh exactly which names to register instead of globbing.
	if len(marketplaceNames) > 0 {
		names := strings.Join(marketplaceNames, ",")
		env = append(env, sandbox.EnvEntry(sandbox.MarketplacesEnv, names))

		if plugins := marketplacePlugins(c.Marketplaces); len(plugins) > 0 {
			list := strings.Join(plugins, ",")
			env = append(env, sandbox.EnvEntry(sandbox.MarketplacePluginsEnv, list))
		}
	}

	return env, nil
}

// runMountList lists the tool's mounts: its own, flag and config mounts, sandbox dirs, marketplaces, instructions, then the CA bundle.
func runMountList(c runConfig, marketplaceMounts []string) ([]sandbox.Mount, error) {
	mounts := slices.Concat(c.Mounts.Base, c.Mounts.SandboxDirs)
	specs := slices.Clone(marketplaceMounts)
	for _, spec := range []string{c.Mounts.Instructions, c.Mounts.CABundle} {
		if spec != "" {
			specs = append(specs, spec)
		}
	}
	for _, spec := range specs {
		m, err := sandbox.ParseMount(spec, c.Homes.Tool, c.Homes.Container)
		if err != nil {
			return nil, err
		}
		mounts = append(mounts, m)
	}
	return mounts, nil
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

// marketplaceEntries returns configured as sync entries.
func marketplaceEntries(configured []precedence.Marketplace) []marketplace.Entry {
	entries := make([]marketplace.Entry, len(configured))
	for i, m := range configured {
		entries[i] = marketplace.Entry{
			Name:        m.Name,
			URL:         m.URL,
			MachineWide: m.MachineWide,
			ProjectName: m.ProjectName,
		}
	}
	return entries
}

// marketplacePlugins returns the plugins of configured, each as <marketplace>/<plugin>.
func marketplacePlugins(configured []precedence.Marketplace) []string {
	var plugins []string
	for _, m := range configured {
		for _, plugin := range m.Plugins {
			plugins = append(plugins, m.Name+"/"+plugin)
		}
	}
	return plugins
}

// toolMarketplaceMounts returns the mount spec and name for each synced marketplace, warning about stale clones.
func toolMarketplaceMounts(results []marketplace.Result) (mounts, names []string) {
	mounts = make([]string, len(results))
	names = make([]string, len(results))
	for i, r := range results {
		if r.Stale {
			logging.Warnf("marketplace %q: %v; using existing clone", r.Entry.Name, r.Warning)
		}
		cloneDir := marketplace.CloneDirName(r.Entry.URL)
		mounts[i] = tools.MarketplaceMount(r.Entry.Name, cloneDir)
		names[i] = r.Entry.Name
	}
	return mounts, names
}

// recordMarketplaceUsage records who uses each result, best-effort.
func recordMarketplaceUsage(baseDir string, results []marketplace.Result, configFile string) {
	if len(results) == 0 {
		return
	}

	cwd, err := os.Getwd()
	if err != nil {
		logging.Warnf("could not record marketplace usage: %v", err)
		return
	}

	if err := marketplace.RecordUsage(baseDir, results, cwd, configFile); err != nil {
		logging.Warnf("could not record marketplace usage: %v", err)
	}
}

// validateEnv rejects entries that override an env var agentic manages.
func validateEnv(entries []string, proxyEnabled, dindEnabled bool, integrations []string) error {
	for _, entry := range entries {
		key, _, _ := strings.Cut(entry, "=")
		if isReservedEnvName(key, proxyEnabled, dindEnabled, integrations) {
			return fmt.Errorf("--env: %q is managed by agentic and cannot be overridden", key)
		}
	}

	return nil
}

// isReservedEnvName reports whether key is an env var agentic manages in a run with or without the proxy and dind, or one
// of the integrations sets, so an env entry can't override it.
func isReservedEnvName(key string, proxyEnabled, dindEnabled bool, integrations []string) bool {
	return sandbox.IsReservedEnvName(key, proxyEnabled, dindEnabled) ||
		slices.Contains(sandbox.IntegrationEnvNames(integrations), key)
}
