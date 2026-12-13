package tools

import (
	"fmt"
	"maps"
	"reflect"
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

// Add adds t; adding an equal tool again is a no-op, another tool under a taken name an error.
func (r *Registry) Add(t Tool) error {
	existing, taken := r.tools[t.Name]
	if !taken {
		r.tools[t.Name] = t.clone()
		return nil
	}
	if reflect.DeepEqual(existing, t) {
		return nil
	}
	return fmt.Errorf("tool %q is already defined", t.Name)
}

// Get returns a copy of the tool named name.
func (r *Registry) Get(name string) (Tool, bool) {
	t, ok := r.tools[name]
	return t.clone(), ok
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

// ImageName returns the image name for tool name in namespace.
func (r *Registry) ImageName(namespace, name string) (string, error) {
	if err := r.Check(name); err != nil {
		return "", err
	}
	if !validNamespace.MatchString(namespace) {
		return "", fmt.Errorf("invalid namespace %q: use lowercase letters and digits, separated by '.', '_' or '-'", namespace)
	}
	return namespace + "-" + name, nil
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
