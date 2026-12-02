package cli

import (
	"strings"
	"testing"
	"time"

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
		assert.Equal(t, "agentic: stored secret github (keychain); refer to it as store:github\n", errLog.String())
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

func Test_runSecretPrune(t *testing.T) {
	t.Run("removes every secret with --yes", func(t *testing.T) {
		// Arrange
		stubSecretStore(t)
		_, err := secretStore.Set("github", []byte("test-secret"), secretstore.SetOptions{})
		require.NoError(t, err)
		errLog := iostreamstest.StubErr(t)
		stubFlag(t, secretPruneCmd, "yes", "true")

		// Act
		err = runSecretPrune(secretPruneCmd, nil)

		// Assert
		require.NoError(t, err)
		entries, err := secretStore.List()
		require.NoError(t, err)
		assert.Empty(t, entries)
		assert.Equal(t, "agentic: pruning stored secrets\n=> github\n", errLog.String())
	})

	t.Run("refuses without a terminal or --yes", func(t *testing.T) {
		// Arrange
		stubSecretStore(t)
		_, err := secretStore.Set("aqua", []byte("test-secret"), secretstore.SetOptions{})
		require.NoError(t, err)

		// Act
		err = runSecretPrune(secretPruneCmd, nil)

		// Assert
		require.EqualError(t, err, "kept the stored secrets; pass --yes to remove them")
		assertStoredSecret(t, "aqua", "test-secret")
	})
}

func Test_readSecretValue(t *testing.T) {
	for _, tc := range []struct {
		name    string
		in      string
		want    []byte
		wantErr string
	}{
		{
			name: "reads piped input",
			in:   "test-secret\n",
			want: []byte("test-secret\n"),
		},
		{
			name:    "wraps a read error",
			in:      strings.Repeat("a", secretstore.MaxValueSize+1),
			wantErr: "read secret: input is larger than 65536 bytes",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			iostreamstest.StubIn(t, tc.in)

			// Act
			got, err := readSecretValue("github")

			// Assert
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func Test_secretRows(t *testing.T) {
	// Arrange
	updated := time.Date(2026, 12, 2, 10, 30, 0, 0, time.UTC)
	entries := []secretstore.Entry{{
		Name:    "github",
		Backend: secretstore.BackendKeychain,
		Updated: updated,
		Expires: time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC),
	}}

	// Act
	rows := secretRows(entries)

	// Assert
	assert.Equal(t, []secretRow{{
		name:    "github",
		backend: "keychain",
		updated: updated.Local().Format(time.DateTime),
		expires: "2027-03-01",
	}}, rows)
}

func Test_formatExpiry(t *testing.T) {
	for _, tc := range []struct {
		name string
		date time.Time
		want string
	}{
		{
			name: "formats a date",
			date: time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC),
			want: "2027-03-01",
		},
		{
			name: "is empty without one",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got := formatExpiry(tc.date)

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}
