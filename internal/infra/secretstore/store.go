// Package secretstore keeps named secrets in the OS keychain, or in private files under agentic home where none works.
package secretstore

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"time"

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

// backend keeps secret values, keyed by secret name.
type backend interface {
	Set(name string, value []byte) error
	Get(name string) ([]byte, error)
	Delete(name string) error
}

// Store keeps its index in dir, the store's dir in agentic home, and values in keychain or file.
type Store struct {
	dir      string
	keychain backend
	file     fileBackend
}

// New returns the store in agenticHome, keeping values in the OS keychain where it works.
func New(agenticHome string) *Store {
	return newStore(agenticHome, systemKeychain{})
}

// newStore returns the store in agenticHome over keychain.
func newStore(agenticHome string, keychain backend) *Store {
	dir := filepath.Join(agenticHome, storeDir)
	return &Store{
		dir:      dir,
		keychain: keychain,
		file:     fileBackend{dir: dir},
	}
}

// Set stores value under name, in the keychain unless opts.File is set or the keychain fails, and returns its entry.
func (s *Store) Set(name string, value []byte, opts SetOptions) (Entry, error) {
	trimmed, err := checkSecret(name, value)
	if err != nil {
		return Entry{}, err
	}
	idx, err := loadIndex(s.dir)
	if err != nil {
		return Entry{}, err
	}

	backend, err := s.write(name, trimmed, opts.File)
	if err != nil {
		return Entry{}, err
	}
	s.dropOldCopy(idx, name, backend)

	entry := Entry{
		Name:    name,
		Backend: backend,
		Updated: time.Now().UTC().Truncate(time.Second),
		Expires: opts.Expires,
	}
	if err := idx.put(entry).save(s.dir); err != nil {
		return Entry{}, err
	}
	return entry, nil
}

// Lookup returns name's entry, and whether the store holds it.
func (s *Store) Lookup(name string) (Entry, bool, error) {
	idx, err := loadIndex(s.dir)
	if err != nil {
		return Entry{}, false, err
	}
	entry, ok := idx.find(name)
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

	value, err := s.backendFor(entry.Backend).Get(name)
	if err != nil {
		return nil, Entry{}, fmt.Errorf("read secret %s from %s: %w", name, entry.Backend, err)
	}
	return value, entry, nil
}

// Remove deletes name's value and entry; ErrNotFound when the store doesn't hold it.
func (s *Store) Remove(name string) error {
	idx, err := loadIndex(s.dir)
	if err != nil {
		return err
	}
	entry, ok := idx.find(name)
	if !ok {
		return fmt.Errorf("%w: %s", ErrNotFound, name)
	}

	if err := s.backendFor(entry.Backend).Delete(name); err != nil {
		return fmt.Errorf("remove secret %s from %s: %w", name, entry.Backend, err)
	}
	return idx.without(name).save(s.dir)
}

// List returns every entry, sorted by name.
func (s *Store) List() ([]Entry, error) {
	return loadIndex(s.dir)
}

// Prune removes every secret, salvaging names from an unreadable index, and the store dir; it returns the names, sorted.
func (s *Store) Prune() ([]string, error) {
	idx, err := s.prunableEntries()
	if err != nil {
		return nil, err
	}

	names := make([]string, len(idx))
	for i, entry := range idx {
		if err := s.deleteEverywhere(entry); err != nil {
			return nil, err
		}
		names[i] = entry.Name
	}
	if err := os.RemoveAll(s.dir); err != nil {
		return nil, fmt.Errorf("remove secret store: %w", err)
	}
	return names, nil
}

// write stores value in the keychain, or in a file when forced or the keychain fails, and returns where it went.
func (s *Store) write(name string, value []byte, forceFile bool) (Backend, error) {
	if !forceFile {
		err := s.keychain.Set(name, value)
		if err == nil {
			return BackendKeychain, nil
		}
		logging.Warnf("keychain unavailable (%v); storing secret %s unencrypted in %s", err, name, s.file.path(name))
	}

	if err := s.file.Set(name, value); err != nil {
		return "", fmt.Errorf("write secret %s: %w", name, err)
	}
	return BackendFile, nil
}

// dropOldCopy removes the value an earlier Set left in another backend, warning on failure: the new one is stored already.
func (s *Store) dropOldCopy(idx index, name string, backend Backend) {
	old, ok := idx.find(name)
	if !ok || old.Backend == backend {
		return
	}
	if err := s.backendFor(old.Backend).Delete(name); err != nil {
		logging.Warnf("could not remove the old %s copy of secret %s: %v", old.Backend, name, err)
	}
}

// prunableEntries returns the index's entries plus one per secret file in the store dir it lacks.
func (s *Store) prunableEntries() (index, error) {
	idx, err := prunableIndex(s.dir)
	if err != nil {
		return nil, err
	}

	files, err := os.ReadDir(s.dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read secret store: %w", err)
	}
	for _, f := range files {
		if _, ok := idx.find(f.Name()); !ok && f.Type().IsRegular() && CheckName(f.Name()) == nil {
			idx = idx.put(Entry{Name: f.Name(), Backend: BackendFile})
		}
	}
	return idx, nil
}

// deleteEverywhere removes entry's value from both backends; a keychain failure only counts where the index put it,
// as Delete fails wherever no keychain works.
func (s *Store) deleteEverywhere(entry Entry) error {
	if err := s.file.Delete(entry.Name); err != nil {
		return fmt.Errorf("remove secret %s from %s: %w", entry.Name, BackendFile, err)
	}

	err := s.keychain.Delete(entry.Name)
	switch {
	case err == nil, entry.Backend == BackendFile:
		return nil
	case entry.Backend == BackendKeychain:
		return fmt.Errorf("remove secret %s from %s: %w", entry.Name, BackendKeychain, err)
	default:
		logging.Warnf("could not remove secret %s from the keychain, if it is there: %v", entry.Name, err)
		return nil
	}
}

// backendFor returns the backend holding values stored with b.
func (s *Store) backendFor(b Backend) backend {
	if b == BackendKeychain {
		return s.keychain
	}
	return s.file
}

// CheckName refuses a name that isn't lowercase letters, digits, - and _, starting with a letter or digit.
func CheckName(name string) error {
	if !validName.MatchString(name) {
		return fmt.Errorf("invalid secret name %q: use up to 63 lowercase letters, digits, - and _, starting with a letter or digit", name)
	}
	return nil
}

// checkSecret checks name and value, and returns value trimmed.
func checkSecret(name string, value []byte) ([]byte, error) {
	if err := CheckName(name); err != nil {
		return nil, err
	}
	return checkValue(value)
}

// checkValue trims value and refuses an empty, oversized or multi-line one.
func checkValue(value []byte) ([]byte, error) {
	if len(value) > MaxValueSize {
		return nil, fmt.Errorf("secret is larger than %d bytes", MaxValueSize)
	}

	trimmed := bytes.TrimSpace(value)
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
