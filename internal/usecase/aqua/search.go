package aqua

import (
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
)

// detailLimit caps the matches Search describes, since each costs a GitHub API call.
const detailLimit = 10

// SearchResult is the registry packages matching a search; Detailed when they carry their latest version and description.
type SearchResult struct {
	Packages []toolimage.AquaPackage
	Detailed bool
}

// Search returns the registry packages whose name contains term, ignoring case, detailed up to detailLimit matches.
func (s *Service) Search(term, registry string) (SearchResult, error) {
	session, err := s.startAqua(registry)
	if err != nil {
		return SearchResult{}, err
	}

	config := toolimage.AquaConfig(nil)
	names, err := session.matchingNames(config, term)
	if err != nil {
		return SearchResult{}, err
	}

	if len(names) == 0 || len(names) > detailLimit {
		return SearchResult{Packages: namesOnly(names)}, nil
	}

	packages, err := session.describe(config, names)
	if err != nil {
		return SearchResult{}, err
	}
	return SearchResult{
		Packages: packages,
		Detailed: true,
	}, nil
}

// matchingNames returns the names in config's registries that contain term, ignoring case.
func (a aquaSession) matchingNames(config, term string) ([]string, error) {
	out, err := a.docker.RunAqua(a.token, config, toolimage.AquaRun, "list")
	if err != nil {
		return nil, err
	}
	names := toolimage.ParseAquaList(out)
	return matching(names, term), nil
}

// describe returns names with their latest version and description.
func (a aquaSession) describe(config string, names []string) ([]toolimage.AquaPackage, error) {
	command := []string{toolimage.AquaRun, "generate", "--detail"}
	command = append(command, names...)
	out, err := a.docker.RunAqua(a.token, config, command...)
	if err != nil {
		return nil, err
	}
	return toolimage.ParseAquaGenerate(out)
}

// matching returns the names containing term, ignoring case.
func matching(names []string, term string) []string {
	term = strings.ToLower(term)
	var matches []string
	for _, name := range names {
		lower := strings.ToLower(name)
		if strings.Contains(lower, term) {
			matches = append(matches, name)
		}
	}
	return matches
}

// namesOnly returns a package per name, without details.
func namesOnly(names []string) []toolimage.AquaPackage {
	packages := make([]toolimage.AquaPackage, 0, len(names))
	for _, name := range names {
		packages = append(packages, toolimage.AquaPackage{Name: name})
	}
	return packages
}
