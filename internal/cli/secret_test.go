package cli

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/infra/secretstore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_runSecretSet(t *testing.T) {
	t.Run("stores piped input and says how to refer to it", func(t *testing.T) {
		// Arrange
		stubSecretStore(t)
		iostreamstest.StubIn(t, "test-secret\n")
		stubFlag(t, secretSetCmd, "expires", "2027-03-01")
		errLog := iostreamstest.StubErr(t)

		// Act
		err := runSecretSet(secretSetCmd, []string{"github"})

		// Assert
		require.NoError(t, err)
		assertStoredSecret(t, "github", "test-secret")
		assert.Equal(t, "agentic: stored secret github (keychain)\n", errLog.String())
		entry, _, err := secretStore.Lookup("github")
		require.NoError(t, err)
		assert.Equal(t, "2027-03-01", formatExpiry(entry.Expires))
	})

	t.Run("refuses to replace a secret without a terminal or --yes", func(t *testing.T) {
		// Arrange
		stubSecretStore(t)
		_, err := secretStore.Set("github", []byte("old-secret"), secretstore.SetOptions{})
		require.NoError(t, err)
		iostreamstest.StubIn(t, "new-secret\n")

		// Act
		err = runSecretSet(secretSetCmd, []string{"github"})

		// Assert
		require.EqualError(t, err, "secret github exists; pass --yes to replace it")
		assertStoredSecret(t, "github", "old-secret")
	})

	t.Run("replaces a secret with --yes", func(t *testing.T) {
		// Arrange
		stubSecretStore(t)
		_, err := secretStore.Set("github", []byte("old-secret"), secretstore.SetOptions{})
		require.NoError(t, err)
		iostreamstest.StubIn(t, "new-secret\n")
		iostreamstest.StubErr(t)
		stubFlag(t, secretSetCmd, "yes", "true")

		// Act
		err = runSecretSet(secretSetCmd, []string{"github"})

		// Assert
		require.NoError(t, err)
		assertStoredSecret(t, "github", "new-secret")
	})

	for _, tc := range []struct {
		name    string
		secret  string
		expires string
		wantErr string
	}{
		{
			name:    "refuses an invalid name before reading",
			secret:  "GitHub",
			wantErr: `invalid secret name "GitHub": use up to 63 lowercase letters, digits, - and _, starting with a letter or digit`,
		},
		{
			name:    "refuses an invalid expiry date",
			secret:  "github",
			expires: "01-03-2027",
			wantErr: `invalid --expires "01-03-2027": use YYYY-MM-DD`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			stubSecretStore(t)
			iostreamstest.StubIn(t, "test-secret\n")
			if tc.expires != "" {
				stubFlag(t, secretSetCmd, "expires", tc.expires)
			}

			// Act
			err := runSecretSet(secretSetCmd, []string{tc.secret})

			// Assert
			require.EqualError(t, err, tc.wantErr)
		})
	}
}

func Test_runSecretList(t *testing.T) {
	t.Run("lists the secrets in a table", func(t *testing.T) {
		// Arrange
		stubSecretStore(t)
		_, err := secretStore.Set("github", []byte("test-secret"), secretstore.SetOptions{})
		require.NoError(t, err)
		var listErr error

		// Act
		out := iostreamstest.CaptureOut(t, func() { listErr = runSecretList(secretListCmd, nil) })

		// Assert
		require.NoError(t, listErr)
		assert.Regexp(t, `^NAME\s+BACKEND\s+UPDATED\s+EXPIRES\ngithub\s+keychain\s+\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}\s+-\n$`, out)
	})

	t.Run("no secrets says so on stderr", func(t *testing.T) {
		// Arrange
		stubSecretStore(t)
		errLog := iostreamstest.StubErr(t)
		var err error

		// Act
		out := iostreamstest.CaptureOut(t, func() { err = runSecretList(secretListCmd, nil) })

		// Assert
		require.NoError(t, err)
		assert.Empty(t, out)
		assert.Equal(t, "agentic: no stored secrets found\n", errLog.String())
	})
}

func Test_runSecretRemove(t *testing.T) {
	// Arrange
	stubSecretStore(t)
	_, err := secretStore.Set("github", []byte("test-secret"), secretstore.SetOptions{})
	require.NoError(t, err)
	errLog := iostreamstest.StubErr(t)

	// Act
	err = runSecretRemove(secretRemoveCmd, []string{"github"})

	// Assert
	require.NoError(t, err)
	_, found, err := secretStore.Lookup("github")
	require.NoError(t, err)
	assert.False(t, found)
	assert.Equal(t, "agentic: removed secret github\n", errLog.String())
}
