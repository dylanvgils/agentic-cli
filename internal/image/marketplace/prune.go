package marketplace

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
)

// PruneKind categorizes the outcome Prune reached for one registry entry or clone dir.
type PruneKind int

const (
	PruneNoRecord PruneKind = iota
	PruneRemoved
	PruneDropped
	PruneKept
	PruneFailed
)

// PruneResult is one message-worthy outcome from Prune.
type PruneResult struct {
	Kind     PruneKind
	DirName  string
	Name     string   // empty for PruneNoRecord
	Projects []string // populated for PruneKept
	Err      error    // why the clone dir couldn't be removed, for PruneFailed
}

// MachineWide holds agentic.json's marketplaces.
type MachineWide struct {
	ConfigFile   string
	Marketplaces []agenticrc.Marketplace
}

// cloneURL returns the URL agentic.json lists for the clone in dirName, or "".
func (m MachineWide) cloneURL(dirName string) string {
	for _, marketplace := range m.Marketplaces {
		if CloneDirName(marketplace.URL) == dirName {
			return marketplace.URL
		}
	}

	return ""
}

// liveProjects returns the projects, and machine's config file, that use name/dirName.
func liveProjects(dirName, name string, projects []string, machine MachineWide) []string {
	var live []string
	if declares(machine.Marketplaces, dirName, name) {
		live = append(live, machine.ConfigFile)
	}

	machineURL := machine.cloneURL(dirName)
	for _, dir := range projects {
		if dir == machine.ConfigFile {
			continue
		}

		project, err := agenticrc.Load(dir)
		if err != nil {
			continue
		}

		marketplaces := project.Config.Marketplaces
		usesMachineClone := machineURL != "" && listsRepo(marketplaces, name, machineURL)
		if usesMachineClone || declares(marketplaces, dirName, name) {
			live = append(live, dir)
		}
	}

	return live
}

// declares reports whether marketplaces has one called name with its clone in dirName.
func declares(marketplaces []agenticrc.Marketplace, dirName, name string) bool {
	return slices.ContainsFunc(marketplaces, func(m agenticrc.Marketplace) bool {
		return m.Name == name && CloneDirName(m.URL) == dirName
	})
}

// listsRepo reports whether marketplaces has one called name for the same repo as url.
func listsRepo(marketplaces []agenticrc.Marketplace, name, url string) bool {
	return slices.ContainsFunc(marketplaces, func(m agenticrc.Marketplace) bool {
		return m.Name == name && precedence.SameRepo(m.URL, url)
	})
}

// Prune drops unreferenced reg entries, removes clone dirs left empty and reports each outcome.
// A clone dir it can't remove keeps its entries, so the next prune tries again.
func Prune(baseDir string, reg *Registry, machine MachineWide) (*Registry, []PruneResult, error) {
	dirNames, err := hostfs.Subdirs(baseDir)
	if err != nil {
		return nil, nil, err
	}

	updated := &Registry{Marketplaces: map[string][]RegistryEntry{}}
	var report []PruneResult

	for _, dirName := range dirNames {
		entries := reg.Marketplaces[dirName]
		if len(entries) == 0 {
			report = append(report, PruneResult{Kind: PruneNoRecord, DirName: dirName})
			continue
		}

		survivors, results := pruneDir(baseDir, dirName, entries, machine)
		report = append(report, results...)
		if len(survivors) > 0 {
			updated.Marketplaces[dirName] = survivors
		}
	}

	return updated, report, nil
}

// pruneDir returns the entries of dirName to keep, removing the clone dir once nothing survives.
func pruneDir(baseDir, dirName string, entries []RegistryEntry, machine MachineWide) ([]RegistryEntry, []PruneResult) {
	survivors, dead := splitLiveEntries(dirName, entries, machine)

	if len(survivors) == 0 {
		dir := filepath.Join(baseDir, dirName)
		if err := os.RemoveAll(dir); err != nil {
			return entries, failedResults(dirName, dead, err)
		}
		return nil, pruneResults(dirName, PruneRemoved, dead)
	}

	report := pruneResults(dirName, PruneDropped, dead)
	for _, entry := range survivors {
		report = append(report, PruneResult{Kind: PruneKept, DirName: dirName, Name: entry.Name, Projects: entry.Projects})
	}

	return survivors, report
}

// splitLiveEntries splits entries by whether they're still used, trimming survivors' Projects.
func splitLiveEntries(dirName string, entries []RegistryEntry, machine MachineWide) (survivors, dead []RegistryEntry) {
	for _, entry := range entries {
		live := liveProjects(dirName, entry.Name, entry.Projects, machine)
		if len(live) == 0 {
			dead = append(dead, entry)
			continue
		}
		entry.Projects = live
		survivors = append(survivors, entry)
	}

	return survivors, dead
}

// pruneResults builds one report entry of kind per entry, name-only (no Projects).
func pruneResults(dirName string, kind PruneKind, entries []RegistryEntry) []PruneResult {
	results := make([]PruneResult, len(entries))
	for i, entry := range entries {
		results[i] = PruneResult{Kind: kind, DirName: dirName, Name: entry.Name}
	}

	return results
}

// failedResults builds one PruneFailed entry with err per entry.
func failedResults(dirName string, entries []RegistryEntry, err error) []PruneResult {
	results := pruneResults(dirName, PruneFailed, entries)
	for i := range results {
		results[i].Err = err
	}

	return results
}
