package tools

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// validNamespace is a Docker repository name component, so an image name never points at another registry or account.
var validNamespace = regexp.MustCompile(`^[a-z0-9]+([._-][a-z0-9]+)*$`)

// Registry is the set of tools agentic knows, by name.
// Images can have other custom tool definitions, see docker.RecordedTool.
type Registry struct {
	tools map[string]Tool
	// builtin are the names given to NewRegistry, which Set never replaces
	builtin map[string]bool
}

// NewRegistry returns a Registry with the built-in tools.
func NewRegistry(tools ...Tool) *Registry {
	byName := make(map[string]Tool, len(tools))
	builtin := make(map[string]bool, len(tools))
	for _, t := range tools {
		byName[t.Name] = t
		builtin[t.Name] = true
	}
	return &Registry{
		tools:   byName,
		builtin: builtin,
	}
}

// Set adds or replaces t; a built-in tool is never replaced.
func (r *Registry) Set(t Tool) error {
	if r.builtin[t.Name] {
		return redefinedError(t.Name)
	}
	r.tools[t.Name] = t.clone()
	return nil
}

// Get returns a copy of the tool named name.
func (r *Registry) Get(name string) (Tool, bool) {
	t, ok := r.tools[name]
	return t.clone(), ok
}

// Builtin returns a copy of the built-in tool named name.
func (r *Registry) Builtin(name string) (Tool, bool) {
	if !r.builtin[name] {
		return Tool{}, false
	}
	return r.Get(name)
}

// Names returns the sorted tool names.
func (r *Registry) Names() []string {
	return slices.Sorted(maps.Keys(r.tools))
}

// Check returns an error if name isn't a known tool.
func (r *Registry) Check(name string) error {
	if _, ok := r.tools[name]; !ok {
		available := strings.Join(r.Names(), ", ")
		return fmt.Errorf("unknown tool %q, available: %s; build a project's own tool in that project first", name, available)
	}
	return nil
}

// ImageName returns the image name for known tool name in namespace.
func (r *Registry) ImageName(namespace, name string) (string, error) {
	if err := r.Check(name); err != nil {
		return "", err
	}
	return ImageName(namespace, name)
}

// ParseImageName splits "myproject-claude" into ("myproject", "claude"); both empty for an unknown tool.
func (r *Registry) ParseImageName(image string) (namespace, name string) {
	for _, known := range r.Names() {
		suffix := "-" + known
		if before, found := strings.CutSuffix(image, suffix); found {
			return before, known
		}
	}
	return "", ""
}

// ImageName returns the image name for tool name in namespace, without checking name.
func ImageName(namespace, name string) (string, error) {
	if !validNamespace.MatchString(namespace) {
		return "", fmt.Errorf("invalid namespace %q: use lowercase letters and digits, separated by '.', '_' or '-'", namespace)
	}
	return namespace + "-" + name, nil
}

func redefinedError(name string) error {
	return fmt.Errorf("tool %q is built in and can't be redefined", name)
}
