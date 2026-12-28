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
	// ProjectName is its name in .agenticrc.toml, empty if not listed there.
	ProjectName string
}

// Marketplaces returns tool's marketplaces: agentic.json's machineWide ones, then rc's.
func Marketplaces(machineWide []agenticrc.Marketplace, rc *agenticrc.Config, tool string) ([]Marketplace, error) {
	merged, err := machineWideFor(machineWide, tool)
	if err != nil {
		return nil, err
	}

	for _, m := range rc.MarketplacesFor(tool) {
		merged, err = addProjectMarketplace(merged, m)
		if err != nil {
			return nil, err
		}
	}

	return merged, nil
}

// machineWideFor validates agentic.json's marketplaces and returns tool's.
func machineWideFor(marketplaces []agenticrc.Marketplace, tool string) ([]Marketplace, error) {
	var result []Marketplace
	for _, m := range marketplaces {
		if err := agenticrc.ValidateMarketplace(m); err != nil {
			return nil, fmt.Errorf("agentic.json: %w", err)
		}

		if m.Tools.Allows(tool) {
			result = append(result, Marketplace{
				Marketplace: m,
				MachineWide: true,
			})
		}
	}

	return result, nil
}

// addProjectMarketplace adds m to merged, or its plugins to the machine-wide one with its url.
func addProjectMarketplace(merged []Marketplace, m agenticrc.Marketplace) ([]Marketplace, error) {
	sameURL := slices.IndexFunc(merged, func(other Marketplace) bool {
		return other.MachineWide && other.URL == m.URL
	})
	if sameURL != -1 {
		match := &merged[sameURL]
		match.Plugins = combine(match.Plugins, m.Plugins)
		match.ProjectName = m.Name

		return merged, nil
	}

	nameTaken := slices.ContainsFunc(merged, func(other Marketplace) bool {
		return other.MachineWide && other.Name == m.Name
	})
	if nameTaken {
		return nil, fmt.Errorf("marketplace %q: .agenticrc.toml and agentic.json list different urls", m.Name)
	}

	return append(merged, Marketplace{
		Marketplace: m,
		ProjectName: m.Name,
	}), nil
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
