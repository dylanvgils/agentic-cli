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

// ImageRef is a tool image's namespace and tool name.
type ImageRef struct {
	Namespace string
	Tool      string
}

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

// ImageName returns ref's image name.
func (r *Registry) ImageName(ref ImageRef) (string, error) {
	if err := r.Check(ref.Tool); err != nil {
		return "", err
	}
	if !validNamespace.MatchString(ref.Namespace) {
		return "", fmt.Errorf("invalid namespace %q: use lowercase letters and digits, separated by '.', '_' or '-'", ref.Namespace)
	}
	return ref.Namespace + "-" + ref.Tool, nil
}

// ParseImageName splits "myproject-claude" into its ImageRef; empty for an unknown tool.
func (r *Registry) ParseImageName(image string) ImageRef {
	for _, name := range r.Names() {
		suffix := "-" + name
		if namespace, found := strings.CutSuffix(image, suffix); found {
			return ImageRef{
				Namespace: namespace,
				Tool:      name,
			}
		}
	}
	return ImageRef{}
}
