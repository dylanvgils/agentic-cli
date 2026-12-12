// Package layers defines a tool image's runtime layers and the stage helpers the image builders share.
package layers

import (
	"cmp"
	"slices"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
)

// Layer is a runtime layer; Name is its --base value, stage name and --<name> version flag.
type Layer struct {
	Name string
	// Title labels its version flag, e.g. "Node.js".
	Title string
	// Version is the default version.
	Version string
	// AptPackages are base-stage packages it needs beyond the base's.
	AptPackages []string
	// Stage builds the layer FROM prevStage; nil for the base.
	Stage func(prevStage, version string) df.Stage
	// Entrypoint blocks run before the tool in an image with this layer.
	Entrypoint []df.Block
}

// Set is the base layer and the extras, in order.
type Set struct {
	layers []Layer
}

// newSet returns the set of base and extras.
func newSet(base Layer, extras ...Layer) *Set {
	all := append([]Layer{base}, extras...)
	return &Set{layers: all}
}

// All returns every layer: the base first, then the extras.
func (s *Set) All() []Layer {
	return slices.Clone(s.layers)
}

// Get returns the layer named name.
func (s *Set) Get(name string) (Layer, bool) {
	i := slices.IndexFunc(s.layers, func(l Layer) bool { return l.Name == name })
	if i < 0 {
		return Layer{}, false
	}
	return s.layers[i], true
}

// Names returns every layer's name: the base first, then the extras.
func (s *Set) Names() []string {
	names := make([]string, len(s.layers))
	for i, l := range s.layers {
		names[i] = l.Name
	}
	return names
}

// Extras returns the extras' names, the values --base accepts.
func (s *Set) Extras() []string {
	names := s.Names()
	return names[1:]
}

// Packages returns the base's apt packages, then those of each of extras.
func (s *Set) Packages(extras []string) []string {
	var all []string
	for _, name := range BuildLayers(extras) {
		l, _ := s.Get(name)
		all = append(all, l.AptPackages...)
	}
	return all
}

// SortExtras returns extras deduplicated and in the set's order.
func (s *Set) SortExtras(extras []string) []string {
	seen := make(map[string]bool, len(extras))
	deduped := make([]string, 0, len(extras))
	for _, e := range extras {
		if !seen[e] {
			seen[e] = true
			deduped = append(deduped, e)
		}
	}

	known := s.Extras()
	slices.SortFunc(deduped, func(a, b string) int {
		return cmp.Compare(slices.Index(known, a), slices.Index(known, b))
	})
	return deduped
}

// BuildLayers returns a build's layers: the base, then extras.
func BuildLayers(extras []string) []string {
	return append([]string{BaseName}, extras...)
}
