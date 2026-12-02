package secretstore

import (
	"errors"
	"fmt"
	"runtime"

	"github.com/godbus/dbus/v5"
	"github.com/zalando/go-keyring"
)

// errNoKeychain marks an error meaning there is no keychain, not a refusal.
var errNoKeychain = errors.New("keychain unavailable")

// errNoKeychainID is returned for a keychain secret in an index without a keychain ID, as v0.67.0 wrote.
var errNoKeychainID = errors.New("the secret index has no keychain id; store the secret again with agentic secret set")

// systemKeychain stores secrets in the OS keychain through go-keyring, under service.
type systemKeychain struct {
	service string
}

// Set stores value under name; an error wraps errNoKeychain when no keychain exists.
func (k systemKeychain) Set(name string, value []byte) error {
	err := keyring.Set(k.service, name, string(value))
	if err != nil && keychainMissing(err) {
		return fmt.Errorf("%w (%w)", errNoKeychain, err)
	}
	return err
}

// Get returns name's value.
func (k systemKeychain) Get(name string) ([]byte, error) {
	value, err := keyring.Get(k.service, name)
	if err != nil {
		return nil, err
	}
	return []byte(value), nil
}

// Delete removes name's value; one that is already gone counts as removed.
func (k systemKeychain) Delete(name string) error {
	err := keyring.Delete(k.service, name)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

// keychainMissing reports whether err means there is no keychain; macOS and Windows always have one.
func keychainMissing(err error) bool {
	if errors.Is(err, keyring.ErrUnsupportedPlatform) {
		return true
	}
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		return false
	}

	var dbusErr dbus.Error
	if errors.As(err, &dbusErr) {
		return dbusErr.Name == "org.freedesktop.DBus.Error.ServiceUnknown"
	}
	// Untyped error: a missing session bus fails again, a dismissed unlock doesn't
	_, connErr := dbus.SessionBus()
	return connErr != nil
}
