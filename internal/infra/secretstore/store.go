// Package secretstore keeps named secrets in the OS keychain, or in private files under agentic home where none works.
package secretstore

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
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

// Store keeps its index and keychain ID in dir, and values in the keychain under that ID's service, or in files.
type Store struct {
	dir string
	// keychain returns the keychain backend of service
	keychain func(service string) backend
	file     fileBackend
}

// New returns the store in agenticHome, keeping values in the OS keychain where it works.
func New(agenticHome string) *Store {
	return newStore(agenticHome, func(service string) backend { return systemKeychain{service: service} })
}

// newStore returns the store in agenticHome over keychain.
func newStore(agenticHome string, keychain func(service string) backend) *Store {
	dir := Dir(agenticHome)
	return &Store{
		dir:      dir,
		keychain: keychain,
		file:     fileBackend{dir: dir},
	}
}

// Set stores value under name, in the keychain unless opts.File is set or no keychain exists, and returns its entry.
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

	b, err := s.backendFor(entry.Backend)
	if err != nil {
		return nil, Entry{}, fmt.Errorf("read secret %s from %s: %w", name, entry.Backend, err)
	}
	value, err := b.Get(name)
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

	if err := s.deleteValue(entry.Backend, name); err != nil {
		return fmt.Errorf("remove secret %s from %s: %w", name, entry.Backend, err)
	}
	return idx.without(name).save(s.dir)
}

// List returns every entry, sorted by name.
func (s *Store) List() ([]Entry, error) {
	return loadIndex(s.dir)
}

// Prune removes every secret and the store dir, even with an unreadable index or keychain ID; it returns the removed
// entries.
func (s *Store) Prune() ([]Entry, error) {
	idx, err := loadIndex(s.dir)
	if err != nil {
		service, _ := readService(s.dir)
		logging.Warnf("secret index %s is unreadable; removing the store - remove its keychain entries of service %s by hand", indexPath(s.dir), cmp.Or(service, servicePrefix+"*"))
	}

	if err := s.deleteKeychainEntries(idx); err != nil {
		return nil, err
	}
	if err := os.RemoveAll(s.dir); err != nil {
		return nil, fmt.Errorf("remove secret store: %w", err)
	}
	return idx, nil
}

// write stores value in the keychain, or in a file when forced or there is no keychain; a refusing keychain fails.
func (s *Store) write(name string, value []byte, forceFile bool) (Backend, error) {
	if !forceFile {
		keychain, err := s.ensureKeychain()
		if err != nil {
			return "", err
		}
		err = keychain.Set(name, value)
		if err == nil {
			return BackendKeychain, nil
		}
		if !errors.Is(err, errNoKeychain) {
			return "", fmt.Errorf("keychain refused secret %s (%w); retry, or store it in a private file with --file", name, err)
		}
		logging.Warnf("%v; storing secret %s unencrypted in %s", err, name, s.file.path(name))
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
	if err := s.deleteValue(old.Backend, name); err != nil {
		logging.Warnf("could not remove the old %s copy of secret %s: %v", old.Backend, name, err)
	}
}

// deleteKeychainEntries removes the keychain values of idx, warning when the keychain ID is unreadable; file values go
// with the store dir.
func (s *Store) deleteKeychainEntries(idx index) error {
	for _, entry := range idx {
		if entry.Backend != BackendKeychain {
			continue
		}
		keychain, err := s.backendFor(BackendKeychain)
		if err != nil {
			logging.Warnf("%v; removing the store - remove its keychain entries by hand", err)
			return nil
		}
		if err := keychain.Delete(entry.Name); err != nil {
			return fmt.Errorf("remove secret %s from %s: %w", entry.Name, BackendKeychain, err)
		}
	}
	return nil
}

// deleteValue removes name's value from the backend holding values stored with b.
func (s *Store) deleteValue(b Backend, name string) error {
	backend, err := s.backendFor(b)
	if err != nil {
		return err
	}
	return backend.Delete(name)
}

// ensureKeychain returns the keychain backend, creating the store's keychain ID on first use.
func (s *Store) ensureKeychain() (backend, error) {
	service, err := readService(s.dir)
	if err == nil && service == "" {
		service, err = createService(s.dir)
	}
	if err != nil {
		return nil, err
	}
	return s.keychain(service), nil
}

// backendFor returns the backend holding values stored with b.
func (s *Store) backendFor(b Backend) (backend, error) {
	if b != BackendKeychain {
		return s.file, nil
	}

	service, err := readService(s.dir)
	if err != nil {
		return nil, err
	}
	if service == "" {
		return nil, fmt.Errorf("keychain id %s is missing", filepath.Join(s.dir, idFile))
	}
	return s.keychain(service), nil
}

// Dir returns the store's dir in agenticHome.
func Dir(agenticHome string) string {
	return filepath.Join(agenticHome, storeDir)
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
	return CheckValue(name, value)
}

// CheckValue trims value and refuses an empty, oversized or multi-line one, naming source in errors.
func CheckValue(source string, value []byte) ([]byte, error) {
	if len(value) > MaxValueSize {
		return nil, fmt.Errorf("secret %s is larger than %d bytes", source, MaxValueSize)
	}

	trimmed := bytes.TrimSpace(value)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("secret %s is empty", source)
	}
	for _, c := range trimmed {
		if c < 0x20 || c == 0x7f {
			return nil, fmt.Errorf("secret %s contains line breaks or control characters", source)
		}
	}
	return trimmed, nil
}
