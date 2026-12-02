package aqua

import (
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
)

// detailLimit caps the matches Search describes, since each costs a GitHub API call.
const detailLimit = 10

// SearchResult is the registry packages matching a search; Detailed when they carry their latest version and description.
type SearchResult struct {
	Packages []tools.AquaPackage
	Detailed bool
}

// Search returns the registry packages whose name contains term, ignoring case, detailed up to detailLimit matches.
func (s *Service) Search(term, registry string) (SearchResult, error) {
	if err := s.docker.BuildAquaImage(tools.AquaImage, tools.BuildOptions{Registry: registry}); err != nil {
		return SearchResult{}, err
	}

	token, err := s.githubToken()
	if err != nil {
		return SearchResult{}, err
	}

	config := tools.AquaConfig(nil)
	names, err := s.matchingNames(token, config, term)
	if err != nil {
		return SearchResult{}, err
	}

	if len(names) == 0 || len(names) > detailLimit {
		return SearchResult{Packages: namesOnly(names)}, nil
	}

	packages, err := s.describe(token, config, names)
	if err != nil {
		return SearchResult{}, err
	}
	return SearchResult{
		Packages: packages,
		Detailed: true,
	}, nil
}

// matchingNames returns the names in config's registries that contain term, ignoring case.
func (s *Service) matchingNames(token, config, term string) ([]string, error) {
	out, err := s.docker.AquaList(tools.AquaImage, token, config)
	if err != nil {
		return nil, err
	}
	return matching(tools.ParseAquaList(out), term), nil
}

// describe returns names with their latest version and description.
func (s *Service) describe(token, config string, names []string) ([]tools.AquaPackage, error) {
	out, err := s.docker.AquaDescribe(tools.AquaImage, token, config, names)
	if err != nil {
		return nil, err
	}
	return tools.ParseAquaGenerate(out)
}

// matching returns the names containing term, ignoring case.
func matching(names []string, term string) []string {
	term = strings.ToLower(term)
	var matches []string
	for _, name := range names {
		if strings.Contains(strings.ToLower(name), term) {
			matches = append(matches, name)
		}
	}
	return matches
}

// namesOnly returns a package per name, without details.
func namesOnly(names []string) []tools.AquaPackage {
	packages := make([]tools.AquaPackage, 0, len(names))
	for _, name := range names {
		packages = append(packages, tools.AquaPackage{Name: name})
	}
	return packages
}
