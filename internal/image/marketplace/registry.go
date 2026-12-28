package marketplace

import (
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
	Projects []string `json:"projects"` // project dirs, or agentic.json if machine-wide
	Stale    bool     `json:"stale"`    // true if the most recent sync fell back to an existing clone
}

// Registry maps CloneDirName(url) to the marketplaces (by local name) sharing that clone.
type Registry struct {
	Marketplaces map[string][]RegistryEntry `json:"marketplaces"`
}

// LoadRegistry reads baseDir's usage registry; a missing file gives an empty one.
func LoadRegistry(baseDir string) (*Registry, error) {
	path := filepath.Join(baseDir, registryFileName)
	reg, err := hostfs.LoadJSON[Registry](path)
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

// RecordUsage records configFile and projectDir against each result they list.
func RecordUsage(baseDir string, results []Result, projectDir, configFile string) error {
	reg, err := LoadRegistry(baseDir)
	if err != nil {
		return err
	}

	for _, r := range results {
		key := CloneDirName(r.Entry.URL)
		entry := RegistryEntry{
			Name:  r.Entry.Name,
			URL:   r.Entry.URL,
			Stale: r.Stale,
		}

		if r.Entry.MachineWide {
			reg.Record(key, entry, configFile)
		}

		if r.Entry.ProjectName != "" {
			entry.Name = r.Entry.ProjectName
			reg.Record(key, entry, projectDir)
		}
	}

	return SaveRegistry(baseDir, reg)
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
