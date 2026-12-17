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

// Registry holds the built-in tools and the stored custom tools' names.
type Registry struct {
	builtin map[string]Tool
	stored  map[string]bool
}

// NewRegistry returns a Registry with the built-in tools.
func NewRegistry(tools ...Tool) *Registry {
	builtin := make(map[string]Tool, len(tools))
	for _, t := range tools {
		builtin[t.Name] = t
	}
	return &Registry{
		builtin: builtin,
		stored:  make(map[string]bool),
	}
}

// Know adds a stored custom tool's name; built-in names are refused.
func (r *Registry) Know(name string) error {
	if _, ok := r.builtin[name]; ok {
		return redefinedError(name)
	}
	r.stored[name] = true
	return nil
}

// Knows reports whether name is a built-in or stored tool.
func (r *Registry) Knows(name string) bool {
	_, ok := r.builtin[name]
	return ok || r.stored[name]
}

// Builtin returns a copy of the built-in tool named name.
func (r *Registry) Builtin(name string) (Tool, bool) {
	t, ok := r.builtin[name]
	return t.clone(), ok
}

// Names returns the sorted tool names.
func (r *Registry) Names() []string {
	names := slices.Collect(maps.Keys(r.builtin))
	names = slices.AppendSeq(names, maps.Keys(r.stored))
	slices.Sort(names)
	return names
}

// Check returns an error if name isn't a known tool.
func (r *Registry) Check(name string) error {
	if !r.Knows(name) {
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
