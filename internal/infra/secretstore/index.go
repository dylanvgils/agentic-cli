package secretstore

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
)

// indexName matches an entry's name field, to salvage names from an unreadable index.
var indexName = regexp.MustCompile(`"name"\s*:\s*"([^"]*)"`)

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

// loadIndex reads the index in dir; a missing one is empty, an unreadable one points to prune.
func loadIndex(dir string) (index, error) {
	data, err := readIndex(dir)
	if err != nil {
		return nil, err
	}
	idx, err := parseIndex(dir, data)
	if err != nil {
		return nil, fmt.Errorf("%w; run agentic secret prune to clear the store", err)
	}
	return idx, nil
}

// prunableIndex returns dir's index; for an unreadable one, with a warning, the entries salvaged from it, backend unknown.
func prunableIndex(dir string) (index, error) {
	data, err := readIndex(dir)
	if err != nil {
		return nil, err
	}

	idx, err := parseIndex(dir, data)
	if err != nil {
		logging.Warnf("%v; removing the secrets it still names - remove other keychain entries of service %s by hand", err, service)
		return salvageIndex(data), nil
	}
	return slices.DeleteFunc(idx, func(e Entry) bool {
		err := CheckName(e.Name)
		if err != nil {
			logging.Warnf("skipping index entry: %v", err)
		}
		return err != nil
	}), nil
}

// readIndex returns the raw index in dir; nil when missing.
func readIndex(dir string) ([]byte, error) {
	data, err := os.ReadFile(indexPath(dir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read secret index: %w", err)
	}
	return data, nil
}

// parseIndex decodes dir's raw index; nil data is empty.
func parseIndex(dir string, data []byte) (index, error) {
	if data == nil {
		return nil, nil
	}
	var idx index
	if err := json.Unmarshal(data, &idx); err != nil {
		return nil, fmt.Errorf("parse secret index %s: %w", indexPath(dir), err)
	}
	return idx, nil
}

// salvageIndex returns the entries with a valid name in a raw, possibly unreadable, index, without their backend.
func salvageIndex(data []byte) index {
	var idx index
	for _, match := range indexName.FindAllSubmatch(data, -1) {
		name := string(match[1])
		if CheckName(name) == nil {
			idx = idx.put(Entry{Name: name})
		}
	}
	return idx
}

// indexPath returns the index file's path in dir.
func indexPath(dir string) string {
	return filepath.Join(dir, indexFile)
}
