package secretstore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"
)

func TestSystemKeychain(t *testing.T) {
	keyring.MockInit()
	keychain := systemKeychain{}

	t.Run("round-trips a value", func(t *testing.T) {
		// Arrange
		require.NoError(t, keychain.Set("github", []byte("test-secret")))
		t.Cleanup(func() { _ = keychain.Delete("github") })

		// Act
		value, err := keychain.Get("github")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []byte("test-secret"), value)
	})

	t.Run("Delete of a missing name succeeds", func(t *testing.T) {
		// Act
		err := keychain.Delete("missing")

		// Assert
		require.NoError(t, err)
	})
}
