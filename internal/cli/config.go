package cli

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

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
	project, err := loadCurrentProject()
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
	fmt.Fprintf(&b, "  registry: %s\n", orNotSet(cfg.Registry))
	fmt.Fprintf(&b, "  docker_context: %s\n", orNotSet(cfg.DockerContext))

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

// printProjectConfig prints project's layers, with the values a run on caps's runtime uses.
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

// projectSections shows every project key with the value a run on caps's runtime takes from rc, and the layer that set it,
// grouped by TOML table.
func projectSections(layers []agenticrc.Layer, rc *agenticrc.Config, caps sandbox.Capabilities) []section {
	limits := precedence.ResourceLimitsFor(sandbox.ResourceLimits{}, rc)
	dindLimits := precedence.DindResourceLimitsFor(sandbox.ResourceLimits{}, rc, limits)
	versions := rc.Build.Versions
	// An error leaves the proxy off; the run reports it
	proxyMode, _ := precedence.ProxyMode(precedence.ProxyInput{}, rc, caps.CredentialsViaProxy)

	return []section{
		{fields: []field{
			scalarField(layers, "namespace", func(rc *agenticrc.Config) string { return rc.Namespace }, precedence.Namespace("", rc)),
			scalarField(layers, "docker_context", func(rc *agenticrc.Config) string { return rc.DockerContext }, rc.DockerContext),
			listField(layers, "marketplaces", marketplaceNames),
		}},
		{header: "build", fields: []field{
			listField(layers, "bases", func(rc *agenticrc.Config) []string { return baseNames(rc, versions) }),
			listField(layers, "apt_packages", func(rc *agenticrc.Config) []string { return rc.Build.AptPackages }),
			listField(layers, "aqua_packages", func(rc *agenticrc.Config) []string { return rc.Build.AquaPackages }),
			listField(layers, "custom_installs", customInstallNames),
		}},
		{header: "run", fields: append(limitFields(layers, func(rc *agenticrc.Config) agenticrc.Limits { return rc.Run.Limits }, limits),
			listField(layers, "mounts", func(rc *agenticrc.Config) []string { return rc.Run.Mounts }),
			listField(layers, "env", envKeys),
			listField(layers, "ports", func(rc *agenticrc.Config) []string { return rc.Run.Ports }),
			listField(layers, "args", toolArgs),
			scalarField(layers, "runtime", func(rc *agenticrc.Config) string { return rc.Run.Runtime }, string(precedence.Runtime("", rc))),
			boolField(layers, "check_updates", func(rc *agenticrc.Config) *bool { return rc.Run.CheckUpdates }, precedence.CheckUpdates(rc)),
		)},
		{header: "run.instructions", fields: []field{
			boolField(layers, "enabled", func(rc *agenticrc.Config) *bool { return rc.Run.Instructions.Enabled }, precedence.InstructionsEnabled(rc)),
			listField(layers, "custom", customInstructions),
		}},
		{header: "run.proxy", fields: []field{
			boolField(layers, "enabled", func(rc *agenticrc.Config) *bool { return rc.Run.Proxy.Enabled }, proxyMode.Enabled()),
			scalarField(layers, "mode", func(rc *agenticrc.Config) string { return rc.Run.Proxy.Mode }, precedence.ProxyModeName(rc)),
			scalarField(layers, "backend", func(rc *agenticrc.Config) string { return rc.Run.Proxy.Backend }, precedence.EffectiveProxyBackend(caps)),
			listField(layers, "allowed_hosts", func(rc *agenticrc.Config) []string { return rc.Run.Proxy.AllowedHosts }),
			listField(layers, "allowed_paths", allowedPaths),
			listField(layers, "credentials", credentialNames),
			listField(layers, "integrations", func(rc *agenticrc.Config) []string { return rc.Run.Proxy.Integrations }),
		}},
		{header: "run.dind", fields: append([]field{
			boolField(layers, "enabled", func(rc *agenticrc.Config) *bool { return rc.Run.Dind.Enabled }, precedence.DindEnabled(precedence.DindInput{}, rc)),
		}, limitFields(layers, func(rc *agenticrc.Config) agenticrc.Limits { return rc.Run.Dind.Limits }, dindLimits)...)},
	}
}

// limitFields returns the pids_limit, cpus and memory fields showing limits, sourced from the layer get picks them from.
func limitFields(layers []agenticrc.Layer, get func(*agenticrc.Config) agenticrc.Limits, limits sandbox.ResourceLimits) []field {
	return []field{
		scalarField(layers, "pids_limit", func(rc *agenticrc.Config) string { return get(rc).PidsLimit }, limits.PidsLimit),
		scalarField(layers, "cpus", func(rc *agenticrc.Config) string { return get(rc).CPUs }, limits.CPUs),
		scalarField(layers, "memory", func(rc *agenticrc.Config) string { return get(rc).Memory }, limits.Memory),
	}
}

// scalarField shows value, sourced from the innermost layer that sets key, else as a default; an empty default is not set.
func scalarField(layers []agenticrc.Layer, key string, get func(*agenticrc.Config) string, value string) field {
	isSet := func(v string) bool { return v != "" }
	path, ok := innermost(layers, get, isSet)
	if !ok && value == "" {
		return field{key: key}
	}

	return field{key: key, entries: []entry{{value: value, source: path}}}
}

// boolField shows value, sourced from the innermost layer that sets key, else as a default.
func boolField(layers []agenticrc.Layer, key string, get func(*agenticrc.Config) *bool, value bool) field {
	isSet := func(v *bool) bool { return v != nil }
	path, _ := innermost(layers, get, isSet)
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

// innermost returns the path of the innermost layer where isSet holds for get's value.
func innermost[T any](layers []agenticrc.Layer, get func(*agenticrc.Config) T, isSet func(T) bool) (string, bool) {
	for i := len(layers) - 1; i >= 0; i-- {
		if isSet(get(layers[i].Config)) {
			return layers[i].Path, true
		}
	}
	return "", false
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

// baseNames returns rc's bases, with their effective version inlined as name@version.
func baseNames(rc *agenticrc.Config, versions map[string]string) []string {
	names := make([]string, len(rc.Build.Bases))
	for i, name := range rc.Build.Bases {
		if v, ok := versions[name]; ok {
			names[i] = name + "@" + v
		} else {
			names[i] = name
		}
	}
	return names
}

// customInstallNames returns the names of rc's custom installs.
func customInstallNames(rc *agenticrc.Config) []string {
	names := make([]string, len(rc.Build.CustomInstalls))
	for i, ci := range rc.Build.CustomInstalls {
		names[i] = ci.Name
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

// credentialNames returns each of rc's credentials as its preset (and host), or its hosts when it has none.
func credentialNames(rc *agenticrc.Config) []string {
	names := make([]string, len(rc.Run.Proxy.Credentials))
	for i, cred := range rc.Run.Proxy.Credentials {
		switch {
		case cred.Preset == "":
			names[i] = strings.Join(cred.Hosts, ", ")
		case cred.Host != "":
			names[i] = cred.Preset + " (" + cred.Host + ")"
		default:
			names[i] = cred.Preset
		}
	}
	return names
}

// marketplaceNames returns each of rc's marketplaces as "name (url)", plus the tools it is limited to.
func marketplaceNames(rc *agenticrc.Config) []string {
	names := make([]string, len(rc.Marketplaces))
	for i, m := range rc.Marketplaces {
		names[i] = fmt.Sprintf("%s (%s)", m.Name, m.URL)
		if len(m.Tools) > 0 {
			names[i] += " tools: " + strings.Join(m.Tools, ", ")
		}
	}
	return names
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

// orNotSet returns v, or "(not set)" when it is empty.
func orNotSet(v string) string {
	if v == "" {
		return "(not set)"
	}
	return v
}
