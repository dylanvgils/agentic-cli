package secretstore

import (
	"errors"

	"github.com/zalando/go-keyring"
)

// systemKeychain stores secrets in the OS keychain through go-keyring.
type systemKeychain struct{}

// SystemKeychain returns the OS keychain.
func SystemKeychain() Keychain {
	return systemKeychain{}
}

// Set stores value under name.
func (systemKeychain) Set(name string, value []byte) error {
	return keyring.Set(service, name, string(value))
}

// Get returns name's value.
func (systemKeychain) Get(name string) ([]byte, error) {
	value, err := keyring.Get(service, name)
	if err != nil {
		return nil, err
	}
	return []byte(value), nil
}

// Delete removes name's value; one that is already gone counts as removed.
func (systemKeychain) Delete(name string) error {
	err := keyring.Delete(service, name)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}
