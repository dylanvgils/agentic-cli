package run

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/dylanvgils/agentic-cli/internal/config/agentichome"
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/config/precedence"
	"github.com/dylanvgils/agentic-cli/internal/image/marketplace"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
)

// ToolNeedsMarketplaceSync reports whether a run of tool syncs marketplaces.
func (s *Service) ToolNeedsMarketplaceSync(tool tools.Tool, rc *agenticrc.Config, toolHome string) bool {
	marketplaces, err := toolMarketplaces(tool, rc, toolHome)
	return err == nil && len(marketplaces) > 0
}

// syncToolMarketplaces returns the marketplaces' mounts and names, synced for a real run.
func (s *Service) syncToolMarketplaces(c runConfig) (mounts, names []string, err error) {
	tool := c.Target.ToolName
	if len(c.Marketplaces) == 0 {
		return nil, nil, nil
	}

	baseDir := filepath.Join(c.Homes.Tool, agentichome.MarketplacesDirName)
	entries := marketplaceEntries(c.Marketplaces)
	if c.DryRun {
		results := unsyncedResults(entries)
		mounts, names = toolMarketplaceMounts(results)
		return mounts, names, nil
	}

	results, err := s.syncMarketplaces(entries, func(e marketplace.Entry) string {
		cloneDir := marketplace.CloneDirName(e.URL)
		return filepath.Join(baseDir, cloneDir)
	})
	if err != nil {
		return nil, nil, fmt.Errorf("sync marketplaces for %s: %w", tool, err)
	}

	mounts, names = toolMarketplaceMounts(results)
	recordMarketplaceUsage(baseDir, results, agentichome.ConfigFile(c.Homes.Tool))
	return mounts, names, nil
}

// toolMarketplaces returns tool's marketplaces, none if it doesn't support them.
func toolMarketplaces(tool tools.Tool, rc *agenticrc.Config, toolHome string) ([]precedence.Marketplace, error) {
	if !tool.SupportsMarketplaces() {
		return nil, nil
	}

	cfg, err := agentichome.LoadConfig(toolHome)
	if err != nil {
		return nil, err
	}

	return precedence.Marketplaces(cfg.Marketplaces, rc, tool.Name)
}

// marketplaceEntries returns configured as sync entries.
func marketplaceEntries(configured []precedence.Marketplace) []marketplace.Entry {
	entries := make([]marketplace.Entry, len(configured))
	for i, m := range configured {
		entries[i] = marketplace.Entry{
			Name:        m.Name,
			URL:         m.URL,
			MachineWide: m.MachineWide,
			ProjectName: m.ProjectName,
		}
	}
	return entries
}

// unsyncedResults returns a result for each entry as if it was synced.
func unsyncedResults(entries []marketplace.Entry) []marketplace.Result {
	results := make([]marketplace.Result, len(entries))
	for i, e := range entries {
		results[i] = marketplace.Result{Entry: e}
	}

	return results
}

// marketplacePlugins returns the plugins of configured, each as <marketplace>/<plugin>.
func marketplacePlugins(configured []precedence.Marketplace) []string {
	var plugins []string
	for _, m := range configured {
		for _, plugin := range m.Plugins {
			plugins = append(plugins, m.Name+"/"+plugin)
		}
	}
	return plugins
}

// toolMarketplaceMounts returns the mount spec and name for each synced marketplace, warning about stale clones.
func toolMarketplaceMounts(results []marketplace.Result) (mounts, names []string) {
	mounts = make([]string, len(results))
	names = make([]string, len(results))
	for i, r := range results {
		if r.Stale {
			logging.Warnf("marketplace %q: %v; using existing clone", r.Entry.Name, r.Warning)
		}
		cloneDir := marketplace.CloneDirName(r.Entry.URL)
		mounts[i] = tools.MarketplaceMount(r.Entry.Name, cloneDir)
		names[i] = r.Entry.Name
	}
	return mounts, names
}

// recordMarketplaceUsage records who uses each result, best-effort.
func recordMarketplaceUsage(baseDir string, results []marketplace.Result, configFile string) {
	if len(results) == 0 {
		return
	}

	cwd, err := os.Getwd()
	if err != nil {
		logging.Warnf("could not record marketplace usage: %v", err)
		return
	}

	if err := marketplace.RecordUsage(baseDir, results, cwd, configFile); err != nil {
		logging.Warnf("could not record marketplace usage: %v", err)
	}
}
