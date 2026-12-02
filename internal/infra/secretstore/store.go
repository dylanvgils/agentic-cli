// Package secretstore keeps named secrets in the OS keychain, or in private files under agentic home where none works.
package secretstore

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
)

// Backend is where a secret's value lives.
type Backend string

const (
	// BackendKeychain is the OS keychain.
	BackendKeychain Backend = "keychain"
	// BackendFile is a private file under agentic home.
	BackendFile Backend = "file"
)

// ErrNotFound is returned for a name the store doesn't hold.
var ErrNotFound = errors.New("secret not found")

// validName matches a secret name: file- and keychain-safe, no dots so it never clashes with the index file.
var validName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

// Entry describes a stored secret; it never holds the value.
type Entry struct {
	Name    string    `json:"name"`
	Backend Backend   `json:"backend"`
	Updated time.Time `json:"updated"`
	// Expires is the user-given expiry date, zero when unknown
	Expires time.Time `json:"expires,omitzero"`
}

// SetOptions are Set's optional settings.
type SetOptions struct {
	// File stores the value in a file even where a keychain works
	File bool
	// Expires is the secret's expiry date, zero when unknown
	Expires time.Time
}

// Keychain is an OS credential store, keyed by secret name.
type Keychain interface {
	// Available reports whether the keychain can be tried at all, e.g. its helper is installed
	Available() bool
	Set(name string, value []byte) error
	Get(name string) ([]byte, error)
	Delete(name string) error
}

// Store holds named secrets under dir, the store's dir in agentic home, and in keychain.
type Store struct {
	dir      string
	keychain Keychain
}

// New returns the store in agenticHome, keeping values in keychain where it works.
func New(agenticHome string, keychain Keychain) *Store {
	return &Store{
		dir:      filepath.Join(agenticHome, storeDir),
		keychain: keychain,
	}
}

// Set stores value under name, in the keychain unless opts.File is set or the keychain fails, and returns its entry.
func (s *Store) Set(name string, value []byte, opts SetOptions) (Entry, error) {
	if err := CheckName(name); err != nil {
		return Entry{}, err
	}
	trimmed, err := checkValue(value)
	if err != nil {
		return Entry{}, err
	}

	index, err := s.loadIndex()
	if err != nil {
		return Entry{}, err
	}

	backend, err := s.write(name, trimmed, opts.File)
	if err != nil {
		return Entry{}, err
	}

	// Drop a value left in the other backend by an earlier Set
	if old, ok := find(index, name); ok && old.Backend != backend {
		s.deleteValue(old)
	}

	entry := Entry{
		Name:    name,
		Backend: backend,
		Updated: time.Now().UTC().Truncate(time.Second),
		Expires: opts.Expires,
	}
	index = slices.DeleteFunc(index, func(e Entry) bool { return e.Name == name })
	index = append(index, entry)
	if err := s.saveIndex(index); err != nil {
		return Entry{}, err
	}
	return entry, nil
}

// Lookup returns name's entry, and whether the store holds it.
func (s *Store) Lookup(name string) (Entry, bool, error) {
	index, err := s.loadIndex()
	if err != nil {
		return Entry{}, false, err
	}
	entry, ok := find(index, name)
	return entry, ok, nil
}

// Get returns name's value and entry; ErrNotFound when the store doesn't hold it.
func (s *Store) Get(name string) ([]byte, Entry, error) {
	entry, ok, err := s.Lookup(name)
	if err != nil {
		return nil, Entry{}, err
	}
	if !ok {
		return nil, Entry{}, fmt.Errorf("%w: %s; add it with: agentic secret set %s", ErrNotFound, name, name)
	}

	value, err := s.read(entry)
	if err != nil {
		return nil, Entry{}, fmt.Errorf("read secret %s from %s: %w", name, entry.Backend, err)
	}
	return value, entry, nil
}

// Remove deletes name's value and entry; ErrNotFound when the store doesn't hold it.
func (s *Store) Remove(name string) error {
	index, err := s.loadIndex()
	if err != nil {
		return err
	}
	entry, ok := find(index, name)
	if !ok {
		return fmt.Errorf("%w: %s", ErrNotFound, name)
	}

	if err := s.removeValue(entry); err != nil {
		return fmt.Errorf("remove secret %s from %s: %w", name, entry.Backend, err)
	}
	index = slices.DeleteFunc(index, func(e Entry) bool { return e.Name == name })
	return s.saveIndex(index)
}

// List returns every entry, sorted by name.
func (s *Store) List() ([]Entry, error) {
	index, err := s.loadIndex()
	if err != nil {
		return nil, err
	}
	slices.SortFunc(index, func(a, b Entry) int { return strings.Compare(a.Name, b.Name) })
	return index, nil
}

// write stores value in the keychain, or in a file when forced or the keychain fails, and returns where it went.
func (s *Store) write(name string, value []byte, forceFile bool) (Backend, error) {
	if !forceFile && s.keychain.Available() {
		err := s.keychain.Set(name, value)
		if err == nil {
			return BackendKeychain, nil
		}
		logging.Warnf("keychain unavailable (%v); storing secret %s unencrypted in %s", err, name, s.valuePath(name))
	} else if !forceFile {
		logging.Warnf("no keychain found; storing secret %s unencrypted in %s", name, s.valuePath(name))
	}

	if err := hostfs.Private.MkdirAll(s.dir); err != nil {
		return "", fmt.Errorf("create secret store: %w", err)
	}
	if err := hostfs.Private.ReplaceFile(s.valuePath(name), value); err != nil {
		return "", fmt.Errorf("write secret %s: %w", name, err)
	}
	return BackendFile, nil
}

// read returns entry's value from its backend, without the line break a keychain helper may add.
func (s *Store) read(entry Entry) ([]byte, error) {
	var value []byte
	var err error
	if entry.Backend == BackendKeychain {
		value, err = s.keychain.Get(entry.Name)
	} else {
		value, err = os.ReadFile(s.valuePath(entry.Name))
	}
	if err != nil {
		return nil, err
	}
	return bytes.TrimSpace(value), nil
}

// removeValue deletes entry's value from its backend; one that is already gone counts as removed.
func (s *Store) removeValue(entry Entry) error {
	if entry.Backend == BackendKeychain {
		return s.keychain.Delete(entry.Name)
	}
	err := os.Remove(s.valuePath(entry.Name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// deleteValue removes entry's value, warning when that fails, since the new value is stored already.
func (s *Store) deleteValue(entry Entry) {
	if err := s.removeValue(entry); err != nil {
		logging.Warnf("could not remove the old %s copy of secret %s: %v", entry.Backend, entry.Name, err)
	}
}

// loadIndex reads the index; a missing one is empty.
func (s *Store) loadIndex() ([]Entry, error) {
	data, err := os.ReadFile(s.indexPath())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read secret index: %w", err)
	}

	var index []Entry
	if err := json.Unmarshal(data, &index); err != nil {
		return nil, fmt.Errorf("parse secret index %s: %w", s.indexPath(), err)
	}
	return index, nil
}

// saveIndex writes index atomically.
func (s *Store) saveIndex(index []Entry) error {
	data, err := json.MarshalIndent(index, "", "  ")
	if err != nil {
		return fmt.Errorf("encode secret index: %w", err)
	}
	if err := hostfs.Private.MkdirAll(s.dir); err != nil {
		return fmt.Errorf("create secret store: %w", err)
	}
	if err := hostfs.Private.ReplaceFile(s.indexPath(), data); err != nil {
		return fmt.Errorf("write secret index: %w", err)
	}
	return nil
}

// valuePath returns the file backend's path for name.
func (s *Store) valuePath(name string) string {
	return filepath.Join(s.dir, name)
}

// indexPath returns the index file's path.
func (s *Store) indexPath() string {
	return filepath.Join(s.dir, indexFile)
}

// CheckName refuses a name that isn't lowercase letters, digits, - and _, starting with a letter or digit.
func CheckName(name string) error {
	if !validName.MatchString(name) {
		return fmt.Errorf("invalid secret name %q: use up to 63 lowercase letters, digits, - and _, starting with a letter or digit", name)
	}
	return nil
}

// checkValue trims value and refuses an empty, oversized or multi-line one.
func checkValue(value []byte) ([]byte, error) {
	if len(value) > MaxValueSize {
		return nil, fmt.Errorf("secret is larger than %d bytes", MaxValueSize)
	}

	trimmed := []byte(strings.TrimSpace(string(value)))
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("secret is empty")
	}
	for _, c := range trimmed {
		if c < 0x20 || c == 0x7f {
			return nil, fmt.Errorf("secret contains line breaks or control characters")
		}
	}
	return trimmed, nil
}

// find returns name's entry in index.
func find(index []Entry, name string) (Entry, bool) {
	i := slices.IndexFunc(index, func(e Entry) bool { return e.Name == name })
	if i < 0 {
		return Entry{}, false
	}
	return index[i], true
}
