package secretstore

import (
	"errors"
	"testing"
)

// fakeKeychain is an in-memory Keychain; setErr makes Set fail.
type fakeKeychain struct {
	unavailable bool
	setErr      error
	values      map[string][]byte
}

// Available reports whether the fake keychain is installed.
func (k *fakeKeychain) Available() bool {
	return !k.unavailable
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

// Delete removes name's value.
func (k *fakeKeychain) Delete(name string) error {
	delete(k.values, name)
	return nil
}

// newTestStore returns a store in a temp agentic home over a fresh fake keychain.
func newTestStore(t *testing.T) (*Store, *fakeKeychain) {
	t.Helper()
	keychain := &fakeKeychain{values: map[string][]byte{}}
	return New(t.TempDir(), keychain), keychain
}
