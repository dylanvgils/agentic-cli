package secretstore

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"
)

func TestSystemKeychain(t *testing.T) {
	keyring.MockInit()
	keychain := systemKeychain{service: "agentic:test"}

	t.Run("round-trips a value under its service", func(t *testing.T) {
		// Arrange
		require.NoError(t, keychain.Set("github", []byte("test-secret")))
		t.Cleanup(func() { _ = keychain.Delete("github") })

		// Act
		value, err := keychain.Get("github")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []byte("test-secret"), value)
		_, err = keyring.Get("agentic", "github")
		require.ErrorIs(t, err, keyring.ErrNotFound)
	})

	t.Run("Delete of a missing name succeeds", func(t *testing.T) {
		// Act
		err := keychain.Delete("missing")

		// Assert
		require.NoError(t, err)
	})
}

func Test_keychainService(t *testing.T) {
	t.Run("differs per home and ignores an unclean path", func(t *testing.T) {
		// Arrange
		home := t.TempDir()

		// Act
		service, unclean, other := keychainService(home), keychainService(home+"/./"), keychainService(t.TempDir())

		// Assert
		assert.Regexp(t, `^agentic:[0-9a-f]{12}$`, service)
		assert.Equal(t, service, unclean)
		assert.NotEqual(t, service, other)
	})

	t.Run("resolves a relative home", func(t *testing.T) {
		// Arrange
		t.Chdir(t.TempDir())
		abs, err := filepath.Abs("home")
		require.NoError(t, err)

		// Act
		service := keychainService("home")

		// Assert
		assert.Equal(t, keychainService(abs), service)
	})
}

func Test_keychainMissing(t *testing.T) {
	secretService := runtime.GOOS != "darwin" && runtime.GOOS != "windows"

	for _, tc := range []struct {
		name          string
		err           error
		secretService bool
		want          bool
	}{
		{
			name: "unsupported platform is missing",
			err:  fmt.Errorf("set: %w", keyring.ErrUnsupportedPlatform),
			want: true,
		},
		{
			name:          "no secret service on the bus is missing",
			err:           dbus.Error{Name: "org.freedesktop.DBus.Error.ServiceUnknown"},
			secretService: true,
			want:          true,
		},
		{
			name:          "a failed service activation is missing",
			err:           dbus.Error{Name: "org.freedesktop.DBus.Error.Spawn.ChildExited"},
			secretService: true,
			want:          true,
		},
		{
			name:          "a locked collection is a refusal",
			err:           dbus.Error{Name: "org.freedesktop.Secret.Error.IsLocked"},
			secretService: true,
		},
		{
			name: "a too large value is a refusal",
			err:  keyring.ErrSetDataTooBig,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			if tc.secretService && !secretService {
				t.Skip("Secret Service errors only occur on Linux and BSD")
			}

			// Act
			missing := keychainMissing(tc.err)

			// Assert
			assert.Equal(t, tc.want, missing)
		})
	}
}

func Test_noKeychainError(t *testing.T) {
	// Arrange
	cause := errors.New("no session bus")

	// Act
	err := error(noKeychainError{err: cause})

	// Assert
	require.EqualError(t, err, "no session bus")
	require.ErrorIs(t, err, cause)
}
