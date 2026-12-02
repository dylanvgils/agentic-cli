package secretstore

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"

	"github.com/godbus/dbus/v5"
	"github.com/zalando/go-keyring"
)

// errNoKeychain marks an error meaning there is no keychain, not a refusal.
var errNoKeychain = errors.New("keychain unavailable")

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

// keychainService returns agenticHome's own keychain service.
func keychainService(agenticHome string) string {
	home, err := filepath.Abs(agenticHome)
	if err != nil {
		home = filepath.Clean(agenticHome)
	}
	sum := sha256.Sum256([]byte(home))
	return servicePrefix + hex.EncodeToString(sum[:])[:serviceHashLen]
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
