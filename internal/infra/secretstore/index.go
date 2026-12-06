package secretstore

import (
	"bytes"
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

// index lists the stored secrets, sorted by name, and the keychain ID their keychain service ends with.
type index struct {
	KeychainID string  `json:"keychain_id,omitempty"`
	Secrets    []Entry `json:"secrets"`
}

// find returns name's entry, and whether the index holds it.
func (idx index) find(name string) (Entry, bool) {
	named := func(e Entry) bool { return e.Name == name }
	i := slices.IndexFunc(idx.Secrets, named)
	if i < 0 {
		return Entry{}, false
	}
	return idx.Secrets[i], true
}

// put returns the index with entry added, replacing one of the same name.
func (idx index) put(entry Entry) index {
	idx = idx.without(entry.Name)
	idx.Secrets = append(idx.Secrets, entry)
	slices.SortFunc(idx.Secrets, func(a, b Entry) int { return strings.Compare(a.Name, b.Name) })
	return idx
}

// without returns the index without name's entry.
func (idx index) without(name string) index {
	named := func(e Entry) bool { return e.Name == name }
	idx.Secrets = slices.DeleteFunc(idx.Secrets, named)
	return idx
}

// service returns the keychain service of idx's secrets; errNoKeychainID when it has no keychain ID.
func (idx index) service() (string, error) {
	if idx.KeychainID == "" {
		return "", errNoKeychainID
	}
	return servicePrefix + idx.KeychainID, nil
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
	path := indexPath(dir)
	if err := hostfs.Private.ReplaceFile(path, data); err != nil {
		return fmt.Errorf("write secret index: %w", err)
	}
	return nil
}

// loadIndex reads the index in dir; a missing one is empty, and v0.67.0's plain list has no keychain ID.
func loadIndex(dir string) (index, error) {
	path := indexPath(dir)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return index{}, nil
	}
	if err != nil {
		return index{}, fmt.Errorf("read secret index: %w", err)
	}

	var idx index
	if bytes.HasPrefix(bytes.TrimSpace(data), []byte("[")) {
		err = json.Unmarshal(data, &idx.Secrets)
	} else {
		err = json.Unmarshal(data, &idx)
	}
	if err != nil {
		return index{}, fmt.Errorf("parse secret index %s: %w; run agentic secret prune to clear the store", path, err)
	}
	return idx, nil
}

// indexPath returns the index file's path in dir.
func indexPath(dir string) string {
	return filepath.Join(dir, indexFile)
}
