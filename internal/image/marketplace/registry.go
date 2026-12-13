package marketplace

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
)

// registryFileName holds the usage registry inside a marketplace baseDir.
const registryFileName = "index.json"

// RegistryEntry records what's known about one synced marketplace clone.
type RegistryEntry struct {
	Name     string   `json:"name"`
	URL      string   `json:"url"`
	Projects []string `json:"projects"` // absolute dirs `agentic run` was invoked from
	Stale    bool     `json:"stale"`    // true if the most recent sync fell back to an existing clone
}

// Registry maps CloneDirName(url) to the marketplaces (by local name) sharing that clone.
type Registry struct {
	Marketplaces map[string][]RegistryEntry `json:"marketplaces"`
	// reset is true when a corrupt file was replaced.
	reset bool
}

// LoadRegistry reads baseDir's usage registry; a missing or corrupt file gives an empty one.
func LoadRegistry(baseDir string) (*Registry, error) {
	path := filepath.Join(baseDir, registryFileName)
	reg, err := hostfs.LoadJSON[Registry](path)
	if isDecodeError(err) {
		empty := Registry{
			Marketplaces: map[string][]RegistryEntry{},
			reset:        true,
		}
		return &empty, nil
	}
	if err != nil {
		return nil, err
	}
	if reg.Marketplaces == nil {
		reg.Marketplaces = map[string][]RegistryEntry{}
	}

	return &reg, nil
}

// SaveRegistry writes reg to baseDir atomically, creating baseDir if needed.
func SaveRegistry(baseDir string, reg *Registry) error {
	path := filepath.Join(baseDir, registryFileName)
	return hostfs.Data.SaveJSON(path, reg)
}

// RecordUsage records projectDir against each result in baseDir's registry; reset is true if a corrupt file was replaced.
func RecordUsage(baseDir string, results []Result, projectDir string) (reset bool, err error) {
	reg, err := LoadRegistry(baseDir)
	if err != nil {
		return false, err
	}

	for _, r := range results {
		key := CloneDirName(r.Entry.URL)
		reg.Record(key, RegistryEntry{Name: r.Entry.Name, URL: r.Entry.URL, Stale: r.Stale}, projectDir)
	}

	err = SaveRegistry(baseDir, reg)
	return reg.Reset(), err
}

// Reset reports whether a corrupt file was replaced, losing its records.
func (reg *Registry) Reset() bool {
	return reg.reset
}

// Record adds projectDir to key's entry matching entry.Name, creating it if needed (deduped, sorted).
func (reg *Registry) Record(key string, entry RegistryEntry, projectDir string) {
	entries := reg.Marketplaces[key]

	for i := range entries {
		if entries[i].Name != entry.Name {
			continue
		}

		entries[i].URL = entry.URL
		entries[i].Stale = entry.Stale
		if !slices.Contains(entries[i].Projects, projectDir) {
			entries[i].Projects = append(entries[i].Projects, projectDir)
			slices.Sort(entries[i].Projects)
		}

		reg.Marketplaces[key] = entries
		return
	}

	entry.Projects = []string{projectDir}
	entries = append(entries, entry)
	slices.SortFunc(entries, func(a, b RegistryEntry) int { return strings.Compare(a.Name, b.Name) })
	reg.Marketplaces[key] = entries
}

// isDecodeError reports whether err is a JSON decode error.
func isDecodeError(err error) bool {
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	return errors.As(err, &syntaxErr) || errors.As(err, &typeErr)
}
