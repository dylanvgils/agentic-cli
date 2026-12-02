//go:build !darwin && !linux && !windows

package secretstore

import "errors"

// systemKeychain is unavailable here, so the store always uses files.
type systemKeychain struct{}

// SystemKeychain returns the OS keychain.
func SystemKeychain() Keychain {
	return systemKeychain{}
}

// Available reports false: no keychain is supported on this OS.
func (systemKeychain) Available() bool {
	return false
}

// Set fails: there is no keychain.
func (systemKeychain) Set(string, []byte) error {
	return errors.New("no keychain on this OS")
}

// Get fails: there is no keychain.
func (systemKeychain) Get(string) ([]byte, error) {
	return nil, errors.New("no keychain on this OS")
}

// Delete fails: there is no keychain.
func (systemKeychain) Delete(string) error {
	return errors.New("no keychain on this OS")
}
