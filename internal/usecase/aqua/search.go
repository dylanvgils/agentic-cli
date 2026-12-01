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

// Search returns the aqua registry packages whose name contains term, ignoring case; up to detailLimit matches come with
// their latest version and description. registry prefixes the helper image's base, as in builds.
func (s *Service) Search(term, registry string) (SearchResult, error) {
	if err := s.docker.BuildAquaImage(tools.AquaImage, tools.BuildOptions{Registry: registry}); err != nil {
		return SearchResult{}, err
	}

	config := tools.AquaConfig(nil)
	out, err := s.docker.AquaList(tools.AquaImage, config)
	if err != nil {
		return SearchResult{}, err
	}

	names := matching(tools.ParseAquaList(out), term)
	if len(names) == 0 || len(names) > detailLimit {
		return SearchResult{Packages: namesOnly(names)}, nil
	}

	out, err = s.docker.AquaDescribe(tools.AquaImage, config, names)
	if err != nil {
		return SearchResult{}, err
	}

	packages, err := tools.ParseAquaGenerate(out)
	if err != nil {
		return SearchResult{}, err
	}
	return SearchResult{Packages: packages, Detailed: true}, nil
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
