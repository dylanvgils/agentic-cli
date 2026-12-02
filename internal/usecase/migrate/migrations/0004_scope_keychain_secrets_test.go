package migrations

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/infra/secretstore"
	"github.com/dylanvgils/agentic-cli/internal/infra/secretstore/secretstoretest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"
)

func TestScopeKeychainSecrets(t *testing.T) {
	t.Run("moves keychain secrets to the home's service and skips file ones", func(t *testing.T) {
		// Arrange
		secretstoretest.StubKeychain(t)
		home := writeSecretIndex(t, `[{"name":"aqua","backend":"file"},{"name":"github","backend":"keychain"}]`)
		require.NoError(t, keyring.Set("agentic", "aqua", "other-secret"))
		require.NoError(t, keyring.Set("agentic", "github", "test-secret"))

		// Act
		err := ScopeKeychainSecrets(home)

		// Assert
		require.NoError(t, err)
		value, err := keyring.Get(secretstore.KeychainService(home), "github")
		require.NoError(t, err)
		assert.Equal(t, "test-secret", value)
		_, err = keyring.Get("agentic", "github")
		require.ErrorIs(t, err, keyring.ErrNotFound)
		_, err = keyring.Get("agentic", "aqua")
		require.NoError(t, err)
	})

	t.Run("a retry keeps an already moved secret", func(t *testing.T) {
		// Arrange
		secretstoretest.StubKeychain(t)
		home := writeSecretIndex(t, `[{"name":"github","backend":"keychain"}]`)
		require.NoError(t, keyring.Set(secretstore.KeychainService(home), "github", "test-secret"))
		stderr := iostreamstest.StubErr(t)

		// Act
		err := ScopeKeychainSecrets(home)

		// Assert
		require.NoError(t, err)
		assert.Empty(t, stderr.String())
	})

	t.Run("warns and goes on when a secret is missing", func(t *testing.T) {
		// Arrange
		secretstoretest.StubKeychain(t)
		home := writeSecretIndex(t, `[{"name":"github","backend":"keychain"}]`)
		stderr := iostreamstest.StubErr(t)

		// Act
		err := ScopeKeychainSecrets(home)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "agentic: warning: could not move secret github to keychain service "+secretstore.KeychainService(home)+
			" (secret not found in keyring); store it again with: agentic secret set github\n", stderr.String())
	})

	t.Run("no-op without a secret index", func(t *testing.T) {
		// Act
		err := ScopeKeychainSecrets(t.TempDir())

		// Assert
		require.NoError(t, err)
	})
}

// writeSecretIndex returns a temp home whose secret index is index.
func writeSecretIndex(t *testing.T, index string) string {
	t.Helper()
	home := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(home, "secrets"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(home, "secrets", "index.json"), []byte(index), 0o600))
	return home
}
