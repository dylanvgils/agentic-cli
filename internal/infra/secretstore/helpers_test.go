package secretstore

import (
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

// fakeKeychain is an in-memory backend for the last service the store asked for; setErr and deleteErr make Set and
// Delete fail.
type fakeKeychain struct {
	service   string
	setErr    error
	deleteErr error
	values    map[string][]byte
}

// Set stores value unless setErr is set.
func (k *fakeKeychain) Set(name string, value []byte) error {
	if k.setErr != nil {
		return k.setErr
	}
	k.values[name] = value
	return nil
}

// Get returns name's value.
func (k *fakeKeychain) Get(name string) ([]byte, error) {
	value, ok := k.values[name]
	if !ok {
		return nil, errors.New("not in the keychain")
	}
	return value, nil
}

// Delete removes name's value unless deleteErr is set.
func (k *fakeKeychain) Delete(name string) error {
	if k.deleteErr != nil {
		return k.deleteErr
	}
	delete(k.values, name)
	return nil
}

// newTestStore returns a store in a temp agentic home over a fresh fake keychain.
func newTestStore(t *testing.T) (*Store, *fakeKeychain) {
	t.Helper()
	keychain := &fakeKeychain{values: map[string][]byte{}}
	return newStoreOver(t.TempDir(), keychain), keychain
}

// newStoreOver returns the store in agenticHome over keychain, recording each service the store asks for.
func newStoreOver(agenticHome string, keychain *fakeKeychain) *Store {
	return newStore(agenticHome, func(service string) backend {
		keychain.service = service
		return keychain
	})
}

// writeLegacyIndex writes store a v0.67.0 index: a plain list, here with one keychain secret, github.
func writeLegacyIndex(t *testing.T, store *Store) {
	t.Helper()
	require.NoError(t, os.MkdirAll(store.dir, 0o700))
	require.NoError(t, os.WriteFile(indexPath(store.dir), []byte(`[{"name": "github", "backend": "keychain"}]`), 0o600))
}

// valueIn returns name's value from the backend holding values stored with b.
func valueIn(t *testing.T, store *Store, b Backend, name string) ([]byte, error) {
	t.Helper()
	idx, err := loadIndex(store.dir)
	require.NoError(t, err)
	backend, err := store.backendFor(idx, b)
	require.NoError(t, err)
	return backend.Get(name)
}
