// Package marketplace syncs git-based plugin marketplace repos onto the host.
package marketplace

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
)

// safeSlugPattern matches characters unsafe for a filesystem path segment.
var safeSlugPattern = regexp.MustCompile(`[^a-zA-Z0-9._-]`)

// Git clones and updates repos; *git.Client does it with the user's git.
type Git interface {
	Clone(url, dir string) error
	FetchReset(dir string) error
}

// Syncer keeps marketplace clones on the host up to date.
type Syncer struct {
	git Git
}

// Entry is one configured marketplace.
type Entry struct {
	Name string
	URL  string
	// MachineWide is true when agentic.json lists it.
	MachineWide bool
	// ProjectName is its name in the project's config, empty if not listed there.
	ProjectName string
}

// Result is the outcome of syncing one Entry.
type Result struct {
	Entry   Entry
	Dir     string // host directory now containing the clone
	Stale   bool   // true if this run's fetch failed and Dir holds a previous clone
	Warning error  // non-nil iff Stale
}

// NewSyncer returns a Syncer running git through g.
func NewSyncer(g Git) *Syncer {
	return &Syncer{git: g}
}

// Sync clones each entry (if missing) or fetches+resets it (if present), in order.
func (s *Syncer) Sync(entries []Entry, dirFor func(e Entry) string) ([]Result, error) {
	if err := checkDuplicateNames(entries); err != nil {
		return nil, err
	}

	results := make([]Result, 0, len(entries))
	for _, e := range entries {
		dir := dirFor(e)
		result, err := s.syncEntry(e, dir)
		if err != nil {
			return nil, err
		}
		results = append(results, result)
	}

	return results, nil
}

func (s *Syncer) syncEntry(e Entry, dir string) (Result, error) {
	exists, err := dirExists(dir)
	if err != nil {
		return Result{}, fmt.Errorf("marketplace %q: %w", e.Name, err)
	}

	if !exists {
		// Create the parent ourselves; git clone would create it with the umask default
		parent := filepath.Dir(dir)
		if err := hostfs.Data.MkdirAll(parent); err != nil {
			return Result{}, fmt.Errorf("marketplace %q: %w", e.Name, err)
		}
		if err := s.git.Clone(e.URL, dir); err != nil {
			_ = os.RemoveAll(dir)
			return Result{}, fmt.Errorf("marketplace %q: %w", e.Name, err)
		}
		return Result{Entry: e, Dir: dir}, nil
	}

	if err := s.git.FetchReset(dir); err != nil {
		return Result{Entry: e, Dir: dir, Stale: true, Warning: err}, nil
	}

	return Result{Entry: e, Dir: dir}, nil
}

// CloneDirName hashes url into a filesystem-safe dir name shared by any project referencing that url.
func CloneDirName(url string) string {
	sum := sha256.Sum256([]byte(url))
	return urlSlug(url) + "-" + hex.EncodeToString(sum[:4])
}

// urlSlug extracts a filesystem-safe label from url's last path segment.
func urlSlug(url string) string {
	trimmed := strings.TrimRight(url, "/")
	trimmed = strings.TrimSuffix(trimmed, ".git")
	if i := strings.LastIndexAny(trimmed, "/:"); i != -1 {
		trimmed = trimmed[i+1:]
	}
	if trimmed == "" {
		return "marketplace"
	}
	return safeSlugPattern.ReplaceAllString(trimmed, "-")
}

func checkDuplicateNames(entries []Entry) error {
	seen := make(map[string]bool, len(entries))
	for _, e := range entries {
		if seen[e.Name] {
			return fmt.Errorf("duplicate marketplace name %q", e.Name)
		}
		seen[e.Name] = true
	}
	return nil
}

func dirExists(dir string) (bool, error) {
	info, err := os.Stat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.IsDir() {
		return false, fmt.Errorf("%s exists and is not a directory", dir)
	}
	return true, nil
}
