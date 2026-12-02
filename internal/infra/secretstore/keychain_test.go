package secretstore

import (
	"fmt"
	"os"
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

func Test_readService(t *testing.T) {
	for _, tc := range []struct {
		name    string
		id      string
		want    string
		wantErr bool
	}{
		{
			name: "no ID yet is no service",
		},
		{
			name: "reads the ID",
			id:   "0123456789abcdef\n",
			want: "agentic:0123456789abcdef",
		},
		{
			name:    "refuses an invalid ID",
			id:      "../agentic",
			wantErr: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			if tc.id != "" {
				require.NoError(t, os.WriteFile(filepath.Join(dir, idFile), []byte(tc.id), 0o600))
			}

			// Act
			service, err := readService(dir)

			// Assert
			if tc.wantErr {
				require.EqualError(t, err, "invalid keychain id in "+filepath.Join(dir, idFile))
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, service)
		})
	}
}

func Test_createService(t *testing.T) {
	// Arrange
	dir := filepath.Join(t.TempDir(), "secrets")

	// Act
	service, err := createService(dir)

	// Assert
	require.NoError(t, err)
	assert.Regexp(t, `^agentic:[0-9a-f]{16}$`, service)
	stored, err := readService(dir)
	require.NoError(t, err)
	assert.Equal(t, service, stored)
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
			name:          "a locked collection is a refusal",
			err:           dbus.Error{Name: "org.freedesktop.Secret.Error.IsLocked"},
			secretService: true,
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
