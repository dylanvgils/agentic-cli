package secretstore

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
)

// index lists the stored secrets, sorted by name.
type index []Entry

// find returns name's entry, and whether the index holds it.
func (idx index) find(name string) (Entry, bool) {
	i := slices.IndexFunc(idx, func(e Entry) bool { return e.Name == name })
	if i < 0 {
		return Entry{}, false
	}
	return idx[i], true
}

// put returns the index with entry added, replacing one of the same name.
func (idx index) put(entry Entry) index {
	updated := append(idx.without(entry.Name), entry)
	slices.SortFunc(updated, func(a, b Entry) int { return strings.Compare(a.Name, b.Name) })
	return updated
}

// without returns the index without name's entry.
func (idx index) without(name string) index {
	return slices.DeleteFunc(idx, func(e Entry) bool { return e.Name == name })
}

// save writes the index to dir atomically.
func (idx index) save(dir string) error {
	data, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return fmt.Errorf("encode secret index: %w", err)
	}
	if err := hostfs.Private.MkdirAll(dir); err != nil {
		return fmt.Errorf("create secret store: %w", err)
	}
	if err := hostfs.Private.ReplaceFile(indexPath(dir), data); err != nil {
		return fmt.Errorf("write secret index: %w", err)
	}
	return nil
}

// loadIndex reads the index in dir; a missing one is empty.
func loadIndex(dir string) (index, error) {
	path := indexPath(dir)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read secret index: %w", err)
	}

	var idx index
	if err := json.Unmarshal(data, &idx); err != nil {
		return nil, fmt.Errorf("parse secret index %s: %w; run agentic secret prune to clear the store", path, err)
	}
	return idx, nil
}

// indexPath returns the index file's path in dir.
func indexPath(dir string) string {
	return filepath.Join(dir, indexFile)
}
