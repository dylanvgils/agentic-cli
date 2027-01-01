package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/dylanvgils/agentic-cli/internal/usecase/run"
	"github.com/spf13/cobra"
)

// addNamespaceFlag registers the --namespace flag on the given command.
func addNamespaceFlag(cmd *cobra.Command) {
	cmd.Flags().StringP("namespace", "n", "", "image namespace (overrides .agenticrc.toml namespace)")
	_ = cmd.RegisterFlagCompletionFunc("namespace", namespacesFunc)
}

// addRegistryFlag registers the --registry flag on the given command.
func addRegistryFlag(cmd *cobra.Command) {
	cmd.Flags().String("registry", "", "registry prefix for base images (e.g. myregistry.example.com); overrides agentic.json registry")
}

// addDryRunFlag registers the --dry-run flag on the given command with usage.
func addDryRunFlag(cmd *cobra.Command, usage string) {
	cmd.Flags().Bool(dryRunFlagName, false, usage)
}

// addAllFlag registers the --all flag on the given command with usage.
func addAllFlag(cmd *cobra.Command, usage string) {
	cmd.Flags().BoolP(allFlagName, "a", false, usage)
}

// addYesFlag registers the --yes flag, which skips the command's question, with usage.
func addYesFlag(cmd *cobra.Command, usage string) {
	cmd.Flags().Bool(yesFlagName, false, usage)
}

// addVersionFlags registers a --<layer> version flag for every known layer on the given command.
func addVersionFlags(cmd *cobra.Command) {
	for _, layer := range layerSet.All() {
		usage := layer.Title + " version (default: " + layer.Version + ")"
		cmd.Flags().String(layer.Name, "", usage)
	}
}

// namespaceFlag returns the --namespace flag value, empty when unset.
func namespaceFlag(cmd *cobra.Command) string {
	v, _ := cmd.Flags().GetString("namespace")
	return v
}

// resolveNamespace returns the effective namespace, preferring the --namespace flag over the rc file value.
func resolveNamespace(cmd *cobra.Command, rc *agenticrc.Config) string {
	flag := namespaceFlag(cmd)
	return precedence.Namespace(flag, rc)
}

// collectRegistry returns the registry prefix from the --registry flag or the tool home config.
func collectRegistry(cmd *cobra.Command) (string, error) {
	v, _ := cmd.Flags().GetString("registry")
	return precedence.Registry(v, toolHome)
}

// addBuildFlags registers the base/apt/dry-run flags shared by build and update; --no-cache is registered separately since its description differs between them.
func addBuildFlags(cmd *cobra.Command) {
	cmd.Flags().StringSlice("base", nil, "extra runtime(s) to layer on top of debian; repeatable or comma-separated (e.g. --base node --base java or --base node,java)")
	cmd.Flags().StringSlice(baseExactFlagName, nil, "extra runtime(s) to layer on top of debian, replacing .agenticrc.toml's bases entirely instead of merging with it; repeatable or comma-separated; pass --base-exact= for debian only")
	cmd.Flags().StringSlice("apt", nil, "apt packages to install in the base stage; repeatable or comma-separated (e.g. --apt make --apt gcc or --apt make,gcc)")
	cmd.Flags().StringSlice(aptExactFlagName, nil, "apt packages to install in the base stage, replacing .agenticrc.toml's apt_packages entirely instead of merging with it; repeatable or comma-separated; pass --apt-exact= for none")
	cmd.Flags().Bool("skip-install-checksum", false, "bypass checksum verification of tool install scripts; only use if a build is broken by a stale pinned checksum")

	cmd.MarkFlagsMutuallyExclusive("base", baseExactFlagName)
	cmd.MarkFlagsMutuallyExclusive("apt", aptExactFlagName)
	_ = cmd.RegisterFlagCompletionFunc("base", baseLayersFunc)
	_ = cmd.RegisterFlagCompletionFunc(baseExactFlagName, baseLayersFunc)

	addRegistryFlag(cmd)
	addVersionFlags(cmd)
}

// addResourceLimitFlags registers the --pids-limit, --cpus, and --memory flags shared by the run and instructions commands.
func addResourceLimitFlags(cmd *cobra.Command) {
	cmd.Flags().String("pids-limit", "", "container PID limit")
	cmd.Flags().String("cpus", "", "CPU limit")
	cmd.Flags().String("memory", "", "memory limit")
}

// addProxyFlags registers the mutually exclusive --proxy, --no-proxy, and --proxy-monitor flags, plus --proxy-integration
// and --proxy-backend, shared by the run and instructions commands.
func addProxyFlags(cmd *cobra.Command) {
	cmd.Flags().Bool("proxy", false, "route egress through the allowlist proxy, the default (overrides config)")
	cmd.Flags().Bool(noProxyFlagName, false, "disable the egress proxy for this run, which opens the network (overrides config)")
	cmd.Flags().Bool(proxyMonitorFlagName, false, "route egress through the proxy without enforcing the allowlist, logging every host (overrides config)")
	cmd.Flags().StringSlice(proxyIntegrationFlag, nil, "route a tool that ignores the proxy env vars through the proxy: "+strings.Join(sandbox.EgressIntegrations(), ", ")+"; repeatable or comma-separated, added to .agenticrc.toml's integrations")
	cmd.Flags().String(proxyBackendFlag, "", "what enforces the allowlist on microsandbox: "+agenticrc.BackendAgentic+" (agentic-proxy, default) or "+agenticrc.BackendNative+" (msb rules); Docker always uses agentic-proxy (overrides config)")
	cmd.MarkFlagsMutuallyExclusive("proxy", noProxyFlagName, proxyMonitorFlagName)
	_ = cmd.RegisterFlagCompletionFunc(proxyIntegrationFlag, proxyIntegrationsFunc)
	_ = cmd.RegisterFlagCompletionFunc(proxyBackendFlag, proxyBackendsFunc)
}

// addDindFlags registers the exclusive --dind/--no-dind pair and the sidecar limit flags.
func addDindFlags(cmd *cobra.Command) {
	cmd.Flags().Bool("dind", false, "start a Docker daemon the tool can use: a rootless sidecar (needs the docker base layer) or, with microsandbox, in the VM (overrides config)")
	cmd.Flags().Bool(noDindFlagName, false, "disable the Docker daemon for this run (overrides config)")
	cmd.Flags().String("dind-pids-limit", "", "Docker sidecar PID limit (Docker runtime only; defaults to the tool's)")
	cmd.Flags().String("dind-cpus", "", "Docker sidecar CPU limit (Docker runtime only; defaults to the tool's)")
	cmd.Flags().String("dind-memory", "", "Docker sidecar memory limit (Docker runtime only; defaults to the tool's)")
	cmd.MarkFlagsMutuallyExclusive("dind", noDindFlagName)
}

// addPortFlag registers --port, shared by the run and instructions commands.
func addPortFlag(cmd *cobra.Command) {
	cmd.Flags().StringArrayP("port", "p", nil, "forward a host port on 127.0.0.1 to the tool (format: PORT or HOST:GUEST); repeatable")
}

// addRuntimeFlag registers the --runtime flag shared by the run and instructions commands.
func addRuntimeFlag(cmd *cobra.Command) {
	cmd.Flags().String("runtime", "", "where the tool runs: "+sandbox.RuntimeNames()+" (overrides config; default "+string(sandbox.RuntimeDocker)+")")
	_ = cmd.RegisterFlagCompletionFunc("runtime", runtimesFunc)
}

// proxyInput reads the proxy-related flags.
func proxyInput(cmd *cobra.Command) precedence.ProxyInput {
	noProxy, _ := cmd.Flags().GetBool(noProxyFlagName)
	monitorFlag, _ := cmd.Flags().GetBool(proxyMonitorFlagName)
	proxyFlag, _ := cmd.Flags().GetBool("proxy")
	integrations, _ := cmd.Flags().GetStringSlice(proxyIntegrationFlag)
	backend, _ := cmd.Flags().GetString(proxyBackendFlag)

	return precedence.ProxyInput{
		NoProxy:      noProxy,
		MonitorFlag:  monitorFlag,
		ProxyFlag:    proxyFlag,
		Integrations: integrations,
		Backend:      backend,
	}
}

// dindInput reads the dind flags.
func dindInput(cmd *cobra.Command) precedence.DindInput {
	dindFlag, _ := cmd.Flags().GetBool("dind")
	noDindFlag, _ := cmd.Flags().GetBool(noDindFlagName)

	return precedence.DindInput{DindFlag: dindFlag, NoDindFlag: noDindFlag}
}

// runtimeFlags reads the flags run and instructions share: home, runtime, proxy, dind and resource limits; an unset
// --runtime stays empty so the config can pick.
func runtimeFlags(cmd *cobra.Command) (run.Flags, error) {
	var runtime sandbox.Runtime
	if name, _ := cmd.Flags().GetString("runtime"); name != "" {
		var err error
		if runtime, err = sandbox.ParseRuntime(name); err != nil {
			return run.Flags{}, err
		}
	}

	proxy := proxyInput(cmd)
	if proxy.Backend != "" {
		if err := agenticrc.CheckProxyBackend(proxy.Backend); err != nil {
			return run.Flags{}, fmt.Errorf("--%s: %w", proxyBackendFlag, err)
		}
	}

	ports, _ := cmd.Flags().GetStringArray("port")
	return run.Flags{
		ToolHome:   toolHome,
		Proxy:      proxy,
		Dind:       dindInput(cmd),
		Limits:     limitFlags(cmd, "pids-limit", "cpus", "memory"),
		DindLimits: limitFlags(cmd, "dind-pids-limit", "dind-cpus", "dind-memory"),
		Runtime:    runtime,
		Ports:      ports,
	}, nil
}

// buildInput reads the build flags.
func buildInput(cmd *cobra.Command) (toolimage.BuildFlags, error) {
	registry, err := collectRegistry(cmd)
	if err != nil {
		return toolimage.BuildFlags{}, err
	}

	flagBases, _ := cmd.Flags().GetStringSlice("base")
	flagApt, _ := cmd.Flags().GetStringSlice("apt")
	noCache, _ := cmd.Flags().GetBool(noCacheFlagName)
	pull, _ := cmd.Flags().GetBool(pullFlagName)
	cacheFrom, _ := cmd.Flags().GetStringArray("cache-from")
	cacheTo, _ := cmd.Flags().GetStringArray("cache-to")
	skipInstallChecksum, _ := cmd.Flags().GetBool("skip-install-checksum")

	return toolimage.BuildFlags{
		Bases:               flagBases,
		BasesExact:          exactFlagValue(cmd, baseExactFlagName),
		VersionOverrides:    collectVersionOverrides(cmd),
		AptPackages:         flagApt,
		AptPackagesExact:    exactFlagValue(cmd, aptExactFlagName),
		NoCache:             noCache,
		Pull:                pull,
		CacheFrom:           cacheFrom,
		CacheTo:             cacheTo,
		Registry:            registry,
		SkipInstallChecksum: skipInstallChecksum,
	}, nil
}

// collectVersionOverrides reads every registered --<layer> flag into a map, omitting unset ones.
func collectVersionOverrides(cmd *cobra.Command) map[string]string {
	names := layerSet.Names()
	overrides := make(map[string]string, len(names))
	for _, name := range names {
		if v, _ := cmd.Flags().GetString(name); v != "" {
			overrides[name] = v
		}
	}
	return overrides
}

// warnSkipInstallChecksum warns that flags turn off install script verification.
func warnSkipInstallChecksum(flags toolimage.BuildFlags) {
	if flags.SkipInstallChecksum {
		logging.Warn("--skip-install-checksum disables install script integrity verification")
	}
}

// requireArgOrAll returns an Args validator requiring a non-empty arg or --all; what names the arg in the error.
func requireArgOrAll(what string) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if all, _ := cmd.Flags().GetBool(allFlagName); len(args) == 0 && !all {
			return errors.New("specify a " + what + " or --all")
		}
		// An unset shell variable must not widen --all to everything
		if len(args) > 0 && args[0] == "" {
			return errors.New("the " + what + " is empty")
		}
		return nil
	}
}

// argOrAllExclusive is an Args validator refusing an arg together with --all, for commands where --all doesn't narrow.
func argOrAllExclusive(cmd *cobra.Command, args []string) error {
	if all, _ := cmd.Flags().GetBool(allFlagName); len(args) > 0 && all {
		return errors.New("an argument and --all can't be used together")
	}
	return nil
}

// knownToolArg is an Args validator refusing a tool neither agentic nor the project knows.
func knownToolArg(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}
	unknownErr := toolRegistry.Check(args[0])
	if unknownErr == nil {
		return nil
	}

	// Report a broken tool file; only the name is checked, so unapproved is fine
	project, err := currentProject(cmd)
	if err != nil {
		return err
	}
	if _, defined := project.Config.Tool(args[0]); defined {
		return nil
	}
	return unknownErr
}

// firstArg returns args[0], or "" when there are no args.
func firstArg(args []string) string {
	if len(args) > 0 {
		return args[0]
	}
	return ""
}

// exactFlagValue returns name's flag value if explicitly passed, or nil otherwise, so resolve can distinguish "not set" from "set empty".
func exactFlagValue(cmd *cobra.Command, name string) *[]string {
	if !cmd.Flags().Changed(name) {
		return nil
	}
	v, _ := cmd.Flags().GetStringSlice(name)
	return &v
}

// limitFlags reads the named PID, CPU and memory flags into ResourceLimits.
func limitFlags(cmd *cobra.Command, pidsLimitFlag, cpusFlag, memoryFlag string) sandbox.ResourceLimits {
	pidsLimit, _ := cmd.Flags().GetString(pidsLimitFlag)
	cpus, _ := cmd.Flags().GetString(cpusFlag)
	memory, _ := cmd.Flags().GetString(memoryFlag)

	return sandbox.ResourceLimits{PidsLimit: pidsLimit, CPUs: cpus, Memory: memory}
}
