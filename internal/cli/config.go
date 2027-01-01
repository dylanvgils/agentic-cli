package cli

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/spf13/cobra"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Show the effective agentic configuration",
	Long: `Show the merged configuration from agentic.json and all .agenticrc.toml files.

With --format toml, print only the merged .agenticrc.toml layers as one standalone file, e.g. to share or back it up.`,
	Args: cobra.NoArgs,
	RunE: showConfig,
}

// entry is one shown value and its source: a layer path, or "" for a default.
type entry struct {
	value  string
	source string
}

// field is one config key and its resolved entries.
type field struct {
	key     string
	list    bool
	entries []entry
}

// section is a TOML table and its fields; the top-level section has no header.
type section struct {
	header string
	fields []field
}

func init() {
	rootCmd.AddCommand(configCmd)
	configCmd.Flags().String(formatFlagName, formatText, "output format: "+formatText+" or "+formatTOML)
	_ = configCmd.RegisterFlagCompletionFunc(formatFlagName, configFormatsFunc)
}

func showConfig(cmd *cobra.Command, _ []string) error {
	project, err := readConfig(cmd)
	if err != nil {
		return err
	}

	format, _ := cmd.Flags().GetString(formatFlagName)
	switch format {
	case formatText:
		return printConfigText(project)
	case formatTOML:
		return printProjectTOML(project.Config)
	default:
		return fmt.Errorf("unknown --%s %q: use %s or %s", formatFlagName, format, formatText, formatTOML)
	}
}

// printConfigText prints the global config, then the project layers with the source of each value.
func printConfigText(project agenticrc.Project) error {
	caps, err := newRunService().Capabilities(project.Config)
	if err != nil {
		return err
	}

	cliConfig, err := agentichome.LoadConfig(toolHome)
	if err != nil {
		return err
	}

	state, err := agentichome.LoadState(toolHome)
	if err != nil {
		return err
	}

	printGlobalConfig(toolHome, cliConfig, state)
	iostreams.Println()
	printProjectConfig(project, caps)
	return nil
}

// printProjectTOML prints rc as a standalone .agenticrc.toml.
func printProjectTOML(rc *agenticrc.Config) error {
	out, err := rc.Encode()
	if err != nil {
		return err
	}

	iostreams.Print(out)
	return nil
}

func printGlobalConfig(home string, cfg *agentichome.Config, state *agentichome.State) {
	var b strings.Builder
	fmt.Fprintf(&b, "Global (%s)\n", agentichome.ConfigFile(home))
	fmt.Fprintf(&b, "  registry: %s\n", cmp.Or(cfg.Registry, "(not set)"))
	fmt.Fprintf(&b, "  docker_context: %s\n", cmp.Or(cfg.DockerContext, "(not set)"))
	writeGlobalDays(&b, "log_retention_days", cfg.LogRetentionDays, cfg.LogRetention())
	writeGlobalDays(&b, "apt_refresh_days", cfg.AptRefreshDays, cfg.AptRefresh())
	fmt.Fprintf(&b, "  allowed_tools: %s\n", allowedTools(cfg.AllowedTools))
	writeGlobalList(&b, "blocked_workspaces", cfg.BlockedWorkspaces)
	writeGlobalList(&b, "marketplaces", marketplaceNames(cfg.Marketplaces))

	stateFile := agentichome.StateFile(home)
	if len(state.TrustedDirs) == 0 {
		fmt.Fprintf(&b, "  trusted_dirs: (none)  [%s]\n", stateFile)
	} else {
		fmt.Fprintf(&b, "  trusted_dirs:  [%s]\n", stateFile)
		for _, dir := range state.TrustedDirs {
			fmt.Fprintf(&b, "    - %s\n", dir)
		}
	}

	iostreams.Print(b.String())
}

// writeGlobalDays writes key with the days in use, marked as default when not configured.
func writeGlobalDays(b *strings.Builder, key string, configured int, used time.Duration) {
	tag := ""
	if configured <= 0 {
		tag = sourceTag("")
	}

	days := int(used / (24 * time.Hour))
	fmt.Fprintf(b, "  %s: %d%s\n", key, days, tag)
}

// writeGlobalList writes key with one value per line.
func writeGlobalList(b *strings.Builder, key string, values []string) {
	if len(values) == 0 {
		fmt.Fprintf(b, "  %s: (none)\n", key)
		return
	}

	fmt.Fprintf(b, "  %s:\n", key)
	for _, value := range values {
		fmt.Fprintf(b, "    - %s\n", value)
	}
}

// printProjectConfig prints project's layers with the values a run on caps uses.
func printProjectConfig(project agenticrc.Project, caps sandbox.Capabilities) {
	layers := project.Layers
	if len(layers) == 0 {
		iostreams.Println("Project (.agenticrc.toml)")
		iostreams.Println("  (no .agenticrc.toml files found)")
		return
	}

	noun := "file"
	if len(layers) > 1 {
		noun = "files"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Project (.agenticrc.toml, %d %s)\n", len(layers), noun)
	for _, s := range projectSections(layers, project.Config, caps) {
		writeSection(&b, s)
	}

	iostreams.Print(b.String())
}

// projectSections returns every project key's run value and source layer, by TOML table.
func projectSections(layers []agenticrc.Layer, rc *agenticrc.Config, caps sandbox.Capabilities) []section {
	limits := precedence.ResourceLimitsFor(sandbox.ResourceLimits{}, rc)
	dindLimits := precedence.DindResourceLimitsFor(sandbox.ResourceLimits{}, rc, limits)
	return []section{
		rootSection(layers, rc),
		buildSection(layers, rc),
		runSection(layers, rc, limits),
		instructionsSection(layers, rc),
		proxySection(layers, rc, caps),
		dindSection(layers, rc, dindLimits),
	}
}

// rootSection returns the top-level keys.
func rootSection(layers []agenticrc.Layer, rc *agenticrc.Config) section {
	namespace := precedence.Namespace("", rc)
	return section{fields: []field{
		scalarField(layers, "namespace", rcNamespace, namespace),
		scalarField(layers, "docker_context", rcDockerContext, rc.DockerContext),
		listField(layers, "marketplaces", rcMarketplaces),
		listField(layers, "tools", definedToolNames),
	}}
}

// buildSection returns the [build] keys.
func buildSection(layers []agenticrc.Layer, rc *agenticrc.Config) section {
	return section{header: "build", fields: []field{
		listField(layers, "bases", rcBases),
		versionsField(layers, rc.Build.Versions),
		listField(layers, "apt_packages", rcAptPackages),
		listField(layers, "aqua_packages", rcAquaPackages),
		listField(layers, "custom_installs", customInstallNames),
	}}
}

// runSection returns the [run] keys, with limits as their run values.
func runSection(layers []agenticrc.Layer, rc *agenticrc.Config, limits sandbox.ResourceLimits) section {
	runtime := precedence.Runtime("", rc)
	checkUpdates := precedence.CheckUpdates(rc)
	storage := precedence.SandboxDirsStorage(rc)
	fields := limitFields(layers, rcRunLimits, limits)
	fields = append(fields,
		listField(layers, "mounts", rcMounts),
		listField(layers, "sandbox_dirs", rcSandboxDirs),
		scalarField(layers, "sandbox_dirs_storage", rcSandboxDirsStorage, storage),
		listField(layers, "env", envKeys),
		listField(layers, "ports", rcPorts),
		listField(layers, "args", toolArgs),
		scalarField(layers, "allowed_tools", rcAllowedTools, allowedTools(rc.Run.AllowedTools)),
		scalarField(layers, "runtime", rcRuntime, string(runtime)),
		boolField(layers, "check_updates", rcCheckUpdates, checkUpdates),
	)
	return section{header: "run", fields: fields}
}

// instructionsSection returns the [run.instructions] keys.
func instructionsSection(layers []agenticrc.Layer, rc *agenticrc.Config) section {
	enabled := precedence.InstructionsEnabled(rc)
	return section{header: "run.instructions", fields: []field{
		boolField(layers, "enabled", rcInstructionsEnabled, enabled),
		listField(layers, "custom", customInstructions),
	}}
}

// proxySection returns the [run.proxy] keys on a runtime offering caps.
func proxySection(layers []agenticrc.Layer, rc *agenticrc.Config, caps sandbox.Capabilities) section {
	dind := precedence.DindEnabled(precedence.DindInput{}, rc)
	active := rc.WithActiveCredentials(dind)

	// An error leaves the proxy off; the run reports it
	proxyMode, _ := precedence.ProxyMode(precedence.ProxyInput{}, active, caps.CredentialsViaProxy)
	modeName := precedence.ProxyModeName(rc)
	backend := precedence.EffectiveProxyBackend(caps)

	return section{header: "run.proxy", fields: []field{
		boolField(layers, "enabled", rcProxyEnabled, proxyMode.Enabled()),
		scalarField(layers, "mode", rcProxyMode, modeName),
		scalarField(layers, "backend", rcProxyBackend, backend),
		listField(layers, "allowed_hosts", rcAllowedHosts),
		listField(layers, "allowed_paths", allowedPaths),
		listField(layers, "credentials", credentialNames),
		listField(layers, "integrations", rcIntegrations),
	}}
}

// dindSection returns the [run.dind] keys, with limits as the daemon's run values.
func dindSection(layers []agenticrc.Layer, rc *agenticrc.Config, limits sandbox.ResourceLimits) section {
	enabled := precedence.DindEnabled(precedence.DindInput{}, rc)
	fields := []field{
		boolField(layers, "enabled", rcDindEnabled, enabled),
	}
	fields = append(fields, limitFields(layers, rcDindLimits, limits)...)
	return section{header: "run.dind", fields: fields}
}

// limitFields returns the pids_limit, cpus and memory fields of limits.
func limitFields(layers []agenticrc.Layer, get func(*agenticrc.Config) agenticrc.Limits, limits sandbox.ResourceLimits) []field {
	return []field{
		scalarField(layers, "pids_limit", func(rc *agenticrc.Config) string { return get(rc).PidsLimit }, limits.PidsLimit),
		scalarField(layers, "cpus", func(rc *agenticrc.Config) string { return get(rc).CPUs }, limits.CPUs),
		scalarField(layers, "memory", func(rc *agenticrc.Config) string { return get(rc).Memory }, limits.Memory),
	}
}

// scalarField shows value with the innermost layer that sets key, else as a default.
func scalarField(layers []agenticrc.Layer, key string, get func(*agenticrc.Config) string, value string) field {
	path, ok := agenticrc.InnermostLayer(layers, func(rc *agenticrc.Config) bool { return get(rc) != "" })
	if !ok && value == "" {
		return field{key: key}
	}

	return field{key: key, entries: []entry{{value: value, source: path}}}
}

// boolField shows value with the innermost layer that sets key, else as a default.
func boolField(layers []agenticrc.Layer, key string, get func(*agenticrc.Config) *bool, value bool) field {
	path, _ := agenticrc.InnermostLayer(layers, func(rc *agenticrc.Config) bool { return get(rc) != nil })
	return field{key: key, entries: []entry{{value: strconv.FormatBool(value), source: path}}}
}

// listField resolves a list key: every layer's values, outermost first.
func listField(layers []agenticrc.Layer, key string, get func(*agenticrc.Config) []string) field {
	f := field{key: key, list: true}
	for _, layer := range layers {
		for _, v := range get(layer.Config) {
			f.entries = append(f.entries, entry{value: v, source: layer.Path})
		}
	}

	return f
}

// versionsField shows each merged version pin with the innermost layer that sets it.
func versionsField(layers []agenticrc.Layer, versions map[string]string) field {
	f := field{key: "versions", list: true}
	for _, name := range slices.Sorted(maps.Keys(versions)) {
		path, _ := agenticrc.InnermostLayer(layers, func(rc *agenticrc.Config) bool {
			return rc.Build.Versions[name] != ""
		})

		pin := entry{
			value:  name + "@" + versions[name],
			source: path,
		}
		f.entries = append(f.entries, pin)
	}

	return f
}

// writeSection writes s's header, if any, and its fields indented below it.
func writeSection(b *strings.Builder, s section) {
	indent := "  "
	if s.header != "" {
		fmt.Fprintf(b, "\n  [%s]\n", s.header)
		indent = "    "
	}

	for _, f := range s.fields {
		writeField(b, f, indent)
	}
}

// writeField writes one key with its values, each tagged with its source layer or (default).
func writeField(b *strings.Builder, f field, indent string) {
	switch {
	case len(f.entries) == 0 && f.list:
		fmt.Fprintf(b, "%s%s: (none)\n", indent, f.key)
	case len(f.entries) == 0:
		fmt.Fprintf(b, "%s%s: (not set)\n", indent, f.key)
	case f.list:
		fmt.Fprintf(b, "%s%s:\n", indent, f.key)
		for _, e := range f.entries {
			fmt.Fprintf(b, "%s  - %s%s\n", indent, e.value, sourceTag(e.source))
		}
	default:
		fmt.Fprintf(b, "%s%s: %s%s\n", indent, f.key, f.entries[0].value, sourceTag(f.entries[0].source))
	}
}

// sourceTag returns the suffix naming where a value came from.
func sourceTag(source string) string {
	if source == "" {
		return "  (default)"
	}
	return "  [" + source + "]"
}

// customInstallNames returns the names of rc's custom installs.
func customInstallNames(rc *agenticrc.Config) []string {
	names := make([]string, len(rc.Build.CustomInstalls))
	for i, ci := range rc.Build.CustomInstalls {
		names[i] = ci.Name
	}
	return names
}

// definedToolNames returns the names of the tools rc defines.
func definedToolNames(rc *agenticrc.Config) []string {
	names := make([]string, len(rc.Tools))
	for i, t := range rc.Tools {
		names[i] = t.Name
	}
	return names
}

// envKeys returns the keys of rc's env entries, leaving out values that may hold secrets.
func envKeys(rc *agenticrc.Config) []string {
	keys := make([]string, len(rc.Run.Env))
	for i, env := range rc.Run.Env {
		keys[i], _, _ = strings.Cut(env, "=")
	}
	return keys
}

// toolArgs returns each tool's args in rc as "tool: args", sorted by tool.
func toolArgs(rc *agenticrc.Config) []string {
	tools := slices.Sorted(maps.Keys(rc.Run.Args))
	entries := make([]string, len(tools))
	for i, tool := range tools {
		entries[i] = tool + ": " + strings.Join(rc.Run.Args[tool], " ")
	}
	return entries
}

// allowedPaths returns each of rc's path rules as its host followed by its paths.
func allowedPaths(rc *agenticrc.Config) []string {
	rules := make([]string, len(rc.Run.Proxy.AllowedPaths))
	for i, rule := range rc.Run.Proxy.AllowedPaths {
		rules[i] = rule.Host + " " + strings.Join(rule.Paths, ", ")
	}
	return rules
}

// credentialNames returns each of rc's credentials as its preset (and host) or hosts, plus its tools.
func credentialNames(rc *agenticrc.Config) []string {
	names := make([]string, len(rc.Run.Proxy.Credentials))
	for i, cred := range rc.Run.Proxy.Credentials {
		switch {
		case cred.Preset == "":
			names[i] = strings.Join(cred.Hosts, ", ")
		case cred.Push:
			names[i] = cred.Preset + " (" + cred.Host + ", push)"
		case cred.Host != "":
			names[i] = cred.Preset + " (" + cred.Host + ")"
		default:
			names[i] = cred.Preset
		}
		names[i] = withTools(names[i], cred.Tools)
	}
	return names
}

// rcMarketplaces returns rc's marketplaces as marketplaceNames lists them.
func rcMarketplaces(rc *agenticrc.Config) []string { return marketplaceNames(rc.Marketplaces) }

// marketplaceNames returns each marketplace as "name (url)", plus its tools and plugins.
func marketplaceNames(marketplaces []agenticrc.Marketplace) []string {
	names := make([]string, len(marketplaces))
	for i, m := range marketplaces {
		name := fmt.Sprintf("%s (%s)", m.Name, m.URL)
		names[i] = withTools(name, m.Tools)
		if len(m.Plugins) > 0 {
			names[i] += " plugins: " + strings.Join(m.Plugins, ", ")
		}
	}
	return names
}

// allowedTools returns tools as one line, or "all tools" when unset.
func allowedTools(tools []string) string {
	joined := strings.Join(tools, ", ")
	return cmp.Or(joined, "all tools")
}

// withTools appends the tools an entry is limited to, if any, to name.
func withTools(name string, tools agenticrc.ToolList) string {
	if len(tools) == 0 {
		return name
	}
	return name + " tools: " + strings.Join(tools, ", ")
}

// customInstructions summarizes rc's custom instructions by line count, since the text can be long.
func customInstructions(rc *agenticrc.Config) []string {
	custom := strings.TrimSpace(rc.Run.Instructions.Custom)
	if custom == "" {
		return nil
	}

	lines := strings.Count(custom, "\n") + 1
	if lines == 1 {
		return []string{"(1 line)"}
	}
	return []string{fmt.Sprintf("(%d lines)", lines)}
}

// rcNamespace returns rc's namespace.
func rcNamespace(rc *agenticrc.Config) string { return rc.Namespace }

// rcDockerContext returns rc's docker_context.
func rcDockerContext(rc *agenticrc.Config) string { return rc.DockerContext }

// rcBases returns rc's [build] bases.
func rcBases(rc *agenticrc.Config) []string { return rc.Build.Bases }

// rcAptPackages returns rc's [build] apt_packages.
func rcAptPackages(rc *agenticrc.Config) []string { return rc.Build.AptPackages }

// rcAquaPackages returns rc's [build] aqua_packages.
func rcAquaPackages(rc *agenticrc.Config) []string { return rc.Build.AquaPackages }

// rcRunLimits returns rc's [run] limits.
func rcRunLimits(rc *agenticrc.Config) agenticrc.Limits { return rc.Run.Limits }

// rcMounts returns rc's [run] mounts.
func rcMounts(rc *agenticrc.Config) []string { return rc.Run.Mounts }

// rcSandboxDirs returns rc's [run] sandbox_dirs.
func rcSandboxDirs(rc *agenticrc.Config) []string { return rc.Run.SandboxDirs }

// rcSandboxDirsStorage returns rc's [run] sandbox_dirs_storage.
func rcSandboxDirsStorage(rc *agenticrc.Config) string { return rc.Run.SandboxDirsStorage }

// rcPorts returns rc's [run] ports.
func rcPorts(rc *agenticrc.Config) []string { return rc.Run.Ports }

// rcAllowedTools returns rc's [run] allowed_tools as one line.
func rcAllowedTools(rc *agenticrc.Config) string { return strings.Join(rc.Run.AllowedTools, ", ") }

// rcRuntime returns rc's [run] runtime.
func rcRuntime(rc *agenticrc.Config) string { return rc.Run.Runtime }

// rcCheckUpdates returns rc's [run] check_updates.
func rcCheckUpdates(rc *agenticrc.Config) *bool { return rc.Run.CheckUpdates }

// rcInstructionsEnabled returns rc's [run.instructions] enabled.
func rcInstructionsEnabled(rc *agenticrc.Config) *bool { return rc.Run.Instructions.Enabled }

// rcProxyEnabled returns rc's [run.proxy] enabled.
func rcProxyEnabled(rc *agenticrc.Config) *bool { return rc.Run.Proxy.Enabled }

// rcProxyMode returns rc's [run.proxy] mode.
func rcProxyMode(rc *agenticrc.Config) string { return rc.Run.Proxy.Mode }

// rcProxyBackend returns rc's [run.proxy] backend.
func rcProxyBackend(rc *agenticrc.Config) string { return rc.Run.Proxy.Backend }

// rcAllowedHosts returns rc's [run.proxy] allowed_hosts.
func rcAllowedHosts(rc *agenticrc.Config) []string { return rc.Run.Proxy.AllowedHosts }

// rcIntegrations returns rc's [run.proxy] integrations.
func rcIntegrations(rc *agenticrc.Config) []string { return rc.Run.Proxy.Integrations }

// rcDindEnabled returns rc's [run.dind] enabled.
func rcDindEnabled(rc *agenticrc.Config) *bool { return rc.Run.Dind.Enabled }

// rcDindLimits returns rc's [run.dind] limits.
func rcDindLimits(rc *agenticrc.Config) agenticrc.Limits { return rc.Run.Dind.Limits }
