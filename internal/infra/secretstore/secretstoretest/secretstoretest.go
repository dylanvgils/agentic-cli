// Package secretstoretest swaps the secret store's OS keychain for an in-memory one in tests.
package secretstoretest

import (
	"testing"

	"github.com/zalando/go-keyring"
)

// StubKeychain gives the test a fresh, empty in-memory keychain; the real one stays unused for the rest of the test binary.
func StubKeychain(t *testing.T) {
	t.Helper()
	keyring.MockInit()
}
