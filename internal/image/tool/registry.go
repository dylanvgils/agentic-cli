package tool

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
type Registry struct {
	tools map[string]Tool
}

// NewRegistry returns a Registry with tools.
func NewRegistry(tools ...Tool) *Registry {
	byName := make(map[string]Tool, len(tools))
	for _, t := range tools {
		byName[t.Name] = t
	}
	return &Registry{tools: byName}
}

// Get returns the tool named name.
func (r *Registry) Get(name string) (Tool, bool) {
	t, ok := r.tools[name]
	return t, ok
}

// Names returns the sorted tool names.
func (r *Registry) Names() []string {
	return slices.Sorted(maps.Keys(r.tools))
}

// Check returns an error if name isn't a known tool.
func (r *Registry) Check(name string) error {
	if _, ok := r.tools[name]; !ok {
		available := strings.Join(r.Names(), ", ")
		return fmt.Errorf("unknown tool %q, available: %s", name, available)
	}
	return nil
}

// ImageName returns the Docker image name for tool in namespace, or an error if the tool or namespace is invalid.
func (r *Registry) ImageName(name, namespace string) (string, error) {
	if err := r.Check(name); err != nil {
		return "", err
	}
	if !validNamespace.MatchString(namespace) {
		return "", fmt.Errorf("invalid namespace %q: use lowercase letters and digits, separated by '.', '_' or '-'", namespace)
	}
	return namespace + "-" + name, nil
}

// ParseImageName splits an image name into namespace and tool by matching its suffix against
// the known tool names, e.g. "myproject-claude" -> ("myproject", "claude", true).
func (r *Registry) ParseImageName(image string) (namespace, tool string, ok bool) {
	for _, name := range r.Names() {
		suffix := "-" + name
		if before, found := strings.CutSuffix(image, suffix); found {
			return before, name, true
		}
	}
	return "", "", false
}
