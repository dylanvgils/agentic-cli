// Package agenticrc loads, merges and validates .agenticrc.toml layers.
package agenticrc

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

const rcFilename = ".agenticrc.toml"

// Build holds build-time settings from a .agenticrc.toml file.
type Build struct {
	Bases          []string          `toml:"bases,omitempty"`
	AptPackages    []string          `toml:"apt_packages,omitempty"`
	AquaPackages   []string          `toml:"aqua_packages,omitempty"`
	Versions       map[string]string `toml:"versions,omitempty"`
	CustomInstalls []CustomInstall   `toml:"custom_installs,omitempty"`
}

// ToolList names tools; an empty list means every tool.
type ToolList []string

// Run holds runtime settings from a .agenticrc.toml file.
type Run struct {
	Mounts []string `toml:"mounts,omitempty"`
	Env    []string `toml:"env,omitempty"`
	Ports  []string `toml:"ports,omitempty"`
	// Args are extra args per tool name, passed before the args given on the command line
	Args         map[string][]string `toml:"args,omitempty"`
	AllowedTools ToolList            `toml:"allowed_tools,omitempty"`
	Runtime      string              `toml:"runtime,omitempty"`
	Proxy        Proxy               `toml:"proxy,omitempty"`
	Dind         Dind                `toml:"dind,omitempty"`
	Instructions Instructions        `toml:"instructions,omitempty"`
	// Tool limits
	Limits
	// CheckUpdates is a pointer so an inner config can explicitly disable a check an outer one enabled; nil or true means it runs.
	CheckUpdates *bool `toml:"check_updates,omitempty"`
}

// Instructions holds environment-instructions settings from a .agenticrc.toml file.
type Instructions struct {
	// Enabled is a pointer so an inner config can explicitly disable a block enabled by an outer one.
	Enabled *bool `toml:"enabled,omitempty"`
	// Custom is free text appended after the generated sections; layers concatenate rather than override.
	Custom string `toml:"custom,omitempty"`
}

// Proxy holds egress-proxy settings from a .agenticrc.toml file. Enabled is a pointer so an inner config can explicitly disable a proxy an outer one enabled.
type Proxy struct {
	Enabled      *bool    `toml:"enabled,omitempty"`
	AllowedHosts []string `toml:"allowed_hosts,omitempty"`
	// Mode selects how the proxy enforces AllowedHosts: "enforce" (default) blocks disallowed hosts, "monitor" only logs the verdict.
	Mode string `toml:"mode,omitempty"`
	// Backend picks what enforces AllowedHosts on microsandbox: "native" (default) msb rules or "agentic" agentic-proxy.
	Backend     string       `toml:"backend,omitempty"`
	Credentials []Credential `toml:"credentials,omitempty"`
	// AllowedPaths allows only some paths on hosts not in AllowedHosts; the proxy decrypts them to check each request
	AllowedPaths []AllowedPath `toml:"allowed_paths,omitempty"`
	// Integrations route tools like Maven through the proxy
	Integrations []string `toml:"integrations,omitempty"`
}

// AllowedPath allows requests to Host whose path matches one of Paths (see urlmatch.MatchPath).
type AllowedPath struct {
	Host  string   `toml:"host,omitempty"`
	Paths []string `toml:"paths,omitempty"`
}

// Credential declares a secret swapped in for a placeholder the tool sends in a header; set either Preset or Hosts+Header.
type Credential struct {
	Preset string   `toml:"preset,omitempty"`
	Hosts  []string `toml:"hosts,omitempty"`
	Header string   `toml:"header,omitempty"`
	// Host is a preset's tenant, e.g. acme.ghe.com for github
	Host string `toml:"host,omitempty"`
	// Env lists tool env vars set to a placeholder so tools that require a key still start
	Env []string `toml:"env,omitempty"`
	// Secret is where the value is read from, e.g. a file path
	Secret string `toml:"secret,omitempty"`
	// Tools overrides which tools get the entry; json omits it when empty, keeping approval hashes
	Tools ToolList `toml:"tools,omitempty" json:",omitempty"`
}

// Dind holds Docker-in-Docker sidecar settings from a .agenticrc.toml file.
type Dind struct {
	// Pointer so an inner config can disable what an outer one enabled
	Enabled *bool `toml:"enabled,omitempty"`
	// Sidecar limits; empty inherits the tool's
	Limits
}

// Limits holds the pids_limit, cpus and memory keys shared by [run] and [run.dind].
type Limits struct {
	PidsLimit string `toml:"pids_limit,omitempty"`
	CPUs      string `toml:"cpus,omitempty"`
	Memory    string `toml:"memory,omitempty"`
}

// Marketplace declares one git-based plugin marketplace to sync and mount into tool containers.
type Marketplace struct {
	Name string `toml:"name,omitempty" json:"name"`
	URL  string `toml:"url,omitempty" json:"url"`
	// Tools restricts which tools this marketplace is mounted into; empty means every tool.
	Tools ToolList `toml:"tools,omitempty" json:"tools,omitempty"`
}

// CustomInstall declares one non-apt tool to install via arbitrary shell commands, applied unconditionally at build time (no --<name> gate).
type CustomInstall struct {
	Name string   `toml:"name,omitempty" json:"name"`
	Run  []string `toml:"run,omitempty" json:"run"`
}

// Config holds the parsed contents of a .agenticrc.toml project config file.
type Config struct {
	Root          bool          `toml:"root,omitempty"`
	Namespace     string        `toml:"namespace,omitempty"`
	DockerContext string        `toml:"docker_context,omitempty"`
	Build         Build         `toml:"build,omitempty"`
	Run           Run           `toml:"run,omitempty"`
	Marketplaces  []Marketplace `toml:"marketplaces,omitempty"`
	// Tools are the project's own coding tools, read from the level's tool files
	Tools []Tool `toml:"tools,omitempty"`
}

// Layer pairs a parsed .agenticrc.toml with the path it was loaded from.
type Layer struct {
	Path   string
	Config *Config
}

// Project is a work dir's .agenticrc.toml layers and their merge, loaded once so every step of a command sees the same config.
type Project struct {
	WorkDir string
	Layers  []Layer
	Config  *Config
}

// Allows reports whether l includes tool.
func (l ToolList) Allows(tool string) bool {
	return len(l) == 0 || slices.Contains(l, tool)
}

// InnermostLayer returns the path of the innermost of layers where set holds, and false when none does.
func InnermostLayer(layers []Layer, set func(*Config) bool) (string, bool) {
	for i := len(layers) - 1; i >= 0; i-- {
		if layers[i].Config != nil && set(layers[i].Config) {
			return layers[i].Path, true
		}
	}
	return "", false
}

// MarketplacesFor returns the marketplace entries applicable to tool.
func (c *Config) MarketplacesFor(tool string) []Marketplace {
	var result []Marketplace
	for _, marketplace := range c.Marketplaces {
		if marketplace.Tools.Allows(tool) {
			result = append(result, marketplace)
		}
	}
	return result
}

// Tool returns the tool named name that c defines.
func (c *Config) Tool(name string) (Tool, bool) {
	i := slices.IndexFunc(c.Tools, func(t Tool) bool { return t.Name == name })
	if i < 0 {
		return Tool{}, false
	}
	return c.Tools[i], true
}

// WithCredentialsFor returns a copy of c with only tool's credentials.
func (c *Config) WithCredentialsFor(tool string, presets []string) *Config {
	scoped := *c
	scoped.Run.Proxy.Credentials = nil
	for _, cred := range c.Run.Proxy.Credentials {
		if cred.appliesTo(tool, presets) {
			scoped.Run.Proxy.Credentials = append(scoped.Run.Proxy.Credentials, cred)
		}
	}
	return &scoped
}

// CheckTool refuses a tool p disallows, naming the innermost file that does.
func (p Project) CheckTool(tool string) error {
	if p.Config.Run.AllowedTools.Allows(tool) {
		return nil
	}

	refuses := func(rc *Config) bool {
		return !rc.Run.AllowedTools.Allows(tool)
	}
	path, _ := InnermostLayer(p.Layers, refuses)
	allowed := strings.Join(p.Config.Run.AllowedTools, ", ")
	return fmt.Errorf("%s is not allowed here: run.allowed_tools in %s allows only %s", tool, path, allowed)
}

// appliesTo reports whether cred goes to tool, which uses presets.
func (cred Credential) appliesTo(tool string, presets []string) bool {
	if len(cred.Tools) > 0 {
		return cred.Tools.Allows(tool)
	}
	everyTool := cred.Preset == "" || cred.Preset == PresetGitHub
	return everyTool || slices.Contains(presets, cred.Preset)
}

// Load walks up from workDir merging the .agenticrc.toml and .agentic/tools layers (stopping at root=true): scalar keys take the innermost
// value, list keys accumulate outermost-first. On error only WorkDir is set.
func Load(workDir string) (Project, error) {
	layers, err := findLayers(workDir)
	if err != nil {
		return Project{WorkDir: workDir}, err
	}

	rc, err := merge(layers)
	if err != nil {
		return Project{WorkDir: workDir}, err
	}

	return Project{
		WorkDir: workDir,
		Layers:  layers,
		Config:  rc,
	}, nil
}

// Parse decodes and validates data as the .agenticrc.toml at path, which only names it in errors.
func Parse(path string, data []byte) (*Config, error) {
	rc := &Config{}
	if err := decodeStrict(data, rc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	if err := validateRC(rc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	return rc, nil
}

// level is one dir's .agenticrc.toml and tools dir paths, each empty if missing.
type level struct {
	rc    string
	tools string
}

// findLayers returns the layers that Load merges, ordered outermost-to-innermost, each paired with its source path.
func findLayers(startDir string) ([]Layer, error) {
	var layers []Layer

	for _, lvl := range collectLevels(startDir) {
		layer, err := loadLevel(lvl)
		if err != nil {
			return nil, err
		}

		onlyEmptyToolsDir := lvl.rc == "" && len(layer.Config.Tools) == 0
		if onlyEmptyToolsDir {
			continue
		}

		layers = append(layers, layer)
		if layer.Config.Root {
			break
		}
	}

	slices.Reverse(layers)
	return layers, nil
}

// collectLevels returns the dirs from startDir up that have a .agenticrc.toml or tools dir, innermost first.
func collectLevels(startDir string) []level {
	var levels []level
	dir := startDir

	for {
		lvl := level{
			rc:    existingPath(filepath.Join(dir, rcFilename), false),
			tools: existingPath(filepath.Join(dir, toolsDir), true),
		}
		if lvl.rc != "" || lvl.tools != "" {
			levels = append(levels, lvl)
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	return levels
}

// existingPath returns path when it exists as a dir (wantDir) or a non-dir, else "".
func existingPath(path string, wantDir bool) string {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() != wantDir {
		return ""
	}
	return path
}

// loadLevel parses lvl into one layer, named after its .agenticrc.toml or else its tools dir.
func loadLevel(lvl level) (Layer, error) {
	rc, err := loadRC(lvl.rc)
	if err != nil {
		return Layer{}, err
	}
	rc.Tools, err = loadToolFiles(lvl.tools)
	if err != nil {
		return Layer{}, err
	}
	return Layer{
		Path:   cmp.Or(lvl.rc, lvl.tools),
		Config: rc,
	}, nil
}

// loadRC parses the .agenticrc.toml at path; an empty path gives an empty config.
func loadRC(path string) (*Config, error) {
	if path == "" {
		return &Config{}, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return Parse(path, data)
}

// decodeStrict decodes TOML data into v, refusing unknown keys.
func decodeStrict(data []byte, v any) error {
	md, err := toml.Decode(string(data), v)
	if err != nil {
		return err
	}
	if keys := md.Undecoded(); len(keys) > 0 {
		return fmt.Errorf("unknown keys: %v", keys)
	}
	return nil
}
