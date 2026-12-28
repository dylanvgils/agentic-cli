package precedence

import (
	"fmt"
	"slices"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
)

// Marketplace is a marketplace a run uses.
type Marketplace struct {
	agenticrc.Marketplace
	// MachineWide is true when agentic.json lists it.
	MachineWide bool
}

// Marketplaces returns tool's marketplaces: agentic.json's machineWide ones, then rc's.
func Marketplaces(machineWide []agenticrc.Marketplace, rc *agenticrc.Config, tool string) ([]Marketplace, error) {
	var merged []Marketplace
	for _, m := range machineWide {
		if err := agenticrc.ValidateMarketplace(m); err != nil {
			return nil, fmt.Errorf("agentic.json: %w", err)
		}
		if m.Tools.Allows(tool) {
			merged = append(merged, Marketplace{
				Marketplace: m,
				MachineWide: true,
			})
		}
	}

	for _, m := range rc.MarketplacesFor(tool) {
		i := slices.IndexFunc(merged, func(other Marketplace) bool {
			return other.MachineWide && (other.URL == m.URL || other.Name == m.Name)
		})
		if i == -1 {
			merged = append(merged, Marketplace{Marketplace: m})
			continue
		}

		if merged[i].URL != m.URL {
			return nil, fmt.Errorf("marketplace %q: .agenticrc.toml and agentic.json list different urls", m.Name)
		}
		merged[i].Plugins = combine(merged[i].Plugins, m.Plugins)
	}
	return merged, nil
}

// combine returns first followed by second's values it lacks.
func combine(first, second []string) []string {
	combined := slices.Clone(first)
	for _, value := range second {
		if !slices.Contains(combined, value) {
			combined = append(combined, value)
		}
	}
	return combined
}
