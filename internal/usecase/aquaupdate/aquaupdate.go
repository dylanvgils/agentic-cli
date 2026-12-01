// Package aquaupdate bumps the pinned [build] aqua_packages of each .agenticrc.toml to their latest versions.
package aquaupdate

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
)

// Bump is one aqua_packages entry: its package, the pinned version and the latest one.
type Bump struct {
	Package string
	Current string
	Latest  string
}

// FileBumps are the aqua_packages entries of one .agenticrc.toml, in file order.
type FileBumps struct {
	Path  string
	Bumps []Bump
}

// Plan is every .agenticrc.toml with aqua packages, outermost first, plus aqua's warnings.
type Plan struct {
	Files    []FileBumps
	Warnings []string
}

// Service finds and writes aqua package updates.
type Service struct {
	docker Docker
}

// Changed reports whether b moves to another version.
func (b Bump) Changed() bool {
	return b.Current != b.Latest
}

// Changed reports whether any entry in p moves to another version.
func (p Plan) Changed() bool {
	for _, file := range p.Files {
		if slices.ContainsFunc(file.Bumps, Bump.Changed) {
			return true
		}
	}
	return false
}

// New returns a Service that runs aqua through d.
func New(d Docker) *Service {
	return &Service{docker: d}
}

// Resolve looks up the latest version of each aqua package in project's layers, only those named in filter when set;
// registry prefixes the helper image's base, as in builds.
func (s *Service) Resolve(project agenticrc.Project, filter []string, registry string) (Plan, error) {
	files, err := collect(project.Layers, filter)
	if err != nil || len(files) == 0 {
		return Plan{}, err
	}

	latest, warnings, err := s.latestVersions(files, registry)
	if err != nil {
		return Plan{}, err
	}

	for _, file := range files {
		for i, bump := range file.Bumps {
			file.Bumps[i].Latest = matchPrefix(bump.Current, latest[bump.Package])
		}
	}

	return Plan{Files: files, Warnings: warnings}, nil
}

// Apply writes plan's changed versions back into their files.
func (s *Service) Apply(plan Plan) error {
	for _, file := range plan.Files {
		if err := applyFile(file); err != nil {
			return err
		}
	}
	return nil
}

// latestVersions runs aqua once over every package in files and returns each package's latest version and aqua's warnings.
func (s *Service) latestVersions(files []FileBumps, registry string) (map[string]string, []string, error) {
	seen := map[string]bool{}
	var packages []string
	for _, file := range files {
		for _, bump := range file.Bumps {
			if !seen[bump.Package] {
				seen[bump.Package] = true
				packages = append(packages, bump.Package+"@"+bump.Current)
			}
		}
	}

	if err := s.docker.BuildAquaImage(tools.AquaImage, tools.BuildOptions{Registry: registry}); err != nil {
		return nil, nil, err
	}

	config := tools.AquaConfig(packages)
	updated, log, err := s.docker.AquaUpdate(tools.AquaImage, config)
	if err != nil {
		return nil, nil, err
	}

	latest := map[string]string{}
	for _, entry := range tools.ParseAquaConfig(updated) {
		name, version, _ := strings.Cut(entry, "@")
		latest[name] = version
	}

	var warnings []string
	for line := range strings.Lines(log) {
		if line = strings.TrimSpace(line); line != "" {
			warnings = append(warnings, line)
		}
	}

	return latest, warnings, nil
}

// collect returns each layer's own aqua packages, limited to filter when set; a filter name in no layer is an error.
func collect(layers []agenticrc.Layer, filter []string) ([]FileBumps, error) {
	found := map[string]bool{}
	var files []FileBumps

	for _, layer := range layers {
		file := FileBumps{Path: layer.Path}
		for _, entry := range layer.Config.Build.AquaPackages {
			name, version, _ := strings.Cut(entry, "@")
			if len(filter) > 0 && !slices.Contains(filter, name) {
				continue
			}
			found[name] = true
			file.Bumps = append(file.Bumps, Bump{Package: name, Current: version, Latest: version})
		}
		if len(file.Bumps) > 0 {
			files = append(files, file)
		}
	}

	for _, name := range filter {
		if !found[name] {
			return nil, fmt.Errorf("aqua package %s is in no .agenticrc.toml that applies here", name)
		}
	}

	return files, nil
}

// matchPrefix returns latest in current's style: with a leading v when current has one, else without; "" keeps current.
func matchPrefix(current, latest string) string {
	if latest == "" {
		return current
	}

	bare := trimV(latest)
	if !startsWithDigit(bare) {
		return latest
	}
	if trimV(current) != current {
		return "v" + bare
	}
	return bare
}

// trimV drops a leading v before a digit, as in v1.2.3.
func trimV(version string) string {
	if rest, ok := strings.CutPrefix(version, "v"); ok && startsWithDigit(rest) {
		return rest
	}
	return version
}

// startsWithDigit reports whether s starts with 0-9.
func startsWithDigit(s string) bool {
	return s != "" && s[0] >= '0' && s[0] <= '9'
}

// applyFile rewrites file's changed entries in its text, checks the result still loads, and writes it.
func applyFile(file FileBumps) error {
	if !slices.ContainsFunc(file.Bumps, Bump.Changed) {
		return nil
	}

	data, err := os.ReadFile(file.Path)
	if err != nil {
		return err
	}

	text, err := rewrite(string(data), file.Bumps)
	if err != nil {
		return fmt.Errorf("%s: %w", file.Path, err)
	}

	if _, err := agenticrc.Parse(file.Path, []byte(text)); err != nil {
		return fmt.Errorf("not writing the update: %w", err)
	}

	return hostfs.Data.WriteFile(file.Path, []byte(text))
}

// rewrite replaces each changed entry's quoted "<package>@<current>" in text, so comments and formatting stay as they are.
func rewrite(text string, bumps []Bump) (string, error) {
	done := map[string]bool{}
	for _, bump := range bumps {
		old := bump.Package + "@" + bump.Current
		if !bump.Changed() || done[old] {
			continue
		}
		done[old] = true

		replaced := false
		for _, quote := range []string{`"`, `'`} {
			quoted := quote + old + quote
			if strings.Contains(text, quoted) {
				text = strings.ReplaceAll(text, quoted, quote+bump.Package+"@"+bump.Latest+quote)
				replaced = true
			}
		}
		if !replaced {
			return "", fmt.Errorf("aqua package %s not found; did the file change?", old)
		}
	}
	return text, nil
}
