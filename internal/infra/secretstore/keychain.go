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

// errNoKeychain marks a keychain error meaning no keychain exists, as opposed to one that refused.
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

// keychainService returns the keychain service of the store in agenticHome, so two homes never share entries.
func keychainService(agenticHome string) string {
	home, err := filepath.Abs(agenticHome)
	if err != nil {
		home = filepath.Clean(agenticHome)
	}
	sum := sha256.Sum256([]byte(home))
	return servicePrefix + hex.EncodeToString(sum[:])[:serviceHashLen]
}

// keychainMissing reports whether a go-keyring error means there is no keychain: an unsupported platform, or no D-Bus
// session bus or Secret Service on Linux and BSD. macOS and Windows always have one, so their errors are refusals.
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
	// go-keyring returns untyped errors both for a missing session bus and a dismissed unlock; only the first fails again
	_, connErr := dbus.SessionBus()
	return connErr != nil
}
