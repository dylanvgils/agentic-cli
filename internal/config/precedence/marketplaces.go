package precedence

import (
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/infra/urlmatch"
)

// Marketplace is a marketplace a run uses.
type Marketplace struct {
	agenticrc.Marketplace
	// MachineWide is true when agentic.json lists it.
	MachineWide bool
	// ProjectName is its name in .agenticrc.toml, empty if not listed there.
	ProjectName string
}

// Marketplaces returns tool's marketplaces, machineWide ones first.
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

// SameRepo reports whether two git URLs point at the same repo.
func SameRepo(a, b string) bool {
	return repoID(a) == repoID(b)
}

// machineWideFor validates agentic.json's marketplaces and returns tool's.
func machineWideFor(marketplaces []agenticrc.Marketplace, tool string) ([]Marketplace, error) {
	var result []Marketplace
	for _, m := range marketplaces {
		if err := agenticrc.ValidateMarketplace(m); err != nil {
			return nil, fmt.Errorf("agentic.json: %w", err)
		}

		if !m.Tools.Allows(tool) {
			continue
		}

		nameTaken := slices.ContainsFunc(result, func(other Marketplace) bool {
			return other.Name == m.Name
		})
		if nameTaken {
			return nil, fmt.Errorf("agentic.json: duplicate marketplace name %q", m.Name)
		}

		result = append(result, Marketplace{
			Marketplace: m,
			MachineWide: true,
		})
	}

	return result, nil
}

// addProjectMarketplace adds m, or its plugins if its repo is machine-wide.
func addProjectMarketplace(merged []Marketplace, m agenticrc.Marketplace) ([]Marketplace, error) {
	sameRepo := slices.IndexFunc(merged, func(other Marketplace) bool {
		return other.MachineWide && SameRepo(other.URL, m.URL)
	})
	if sameRepo != -1 {
		match := &merged[sameRepo]
		match.Plugins = combine(match.Plugins, m.Plugins)
		match.ProjectName = m.Name

		return merged, nil
	}

	sameName := slices.IndexFunc(merged, func(other Marketplace) bool {
		return other.Name == m.Name
	})
	if sameName != -1 && !merged[sameName].MachineWide {
		return nil, fmt.Errorf("duplicate marketplace name %q", m.Name)
	}
	if sameName != -1 {
		return nil, fmt.Errorf("marketplace %q: .agenticrc.toml and agentic.json list different repos", m.Name)
	}

	return append(merged, Marketplace{
		Marketplace: m,
		ProjectName: m.Name,
	}), nil
}

// repoID returns gitURL's host and path, lower-cased as git hosts ignore case.
func repoID(gitURL string) string {
	host, path := splitGitURL(gitURL)
	path = strings.Trim(path, "/")
	path = strings.TrimSuffix(path, ".git")

	return urlmatch.NormalizeHost(host) + "/" + strings.ToLower(path)
}

// splitGitURL splits a URL or [user@]host:path, without an ssh or default https port.
func splitGitURL(gitURL string) (host, path string) {
	if !strings.Contains(gitURL, "://") {
		host, path, _ = strings.Cut(gitURL, ":")
		return host[strings.Index(host, "@")+1:], path
	}

	u, err := url.Parse(gitURL)
	if err != nil {
		return gitURL, ""
	}
	if u.Scheme == "ssh" || u.Port() == "443" {
		return u.Hostname(), u.Path
	}
	return u.Host, u.Path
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
