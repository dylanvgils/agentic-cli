package docker

import (
	"errors"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCheckDaemon(t *testing.T) {
	client := newTestClient()

	t.Run("returns nil when daemon running", func(t *testing.T) {
		// Arrange
		stubDockerRunFixed(t, client, "", nil)

		// Act
		err := client.CheckDaemon()

		// Assert
		require.NoError(t, err)
	})

	t.Run("returns ErrDaemonNotRunning when daemon down", func(t *testing.T) {
		// Arrange
		stubDockerRunFixed(t, client, "", errors.New("stub: daemon down"))

		// Act
		err := client.CheckDaemon()

		// Assert
		assert.Equal(t, ErrDaemonNotRunning, err)
	})
}

func TestClient_CPUs(t *testing.T) {
	client := newTestClient()

	t.Run("returns the daemon's CPU count", func(t *testing.T) {
		// Arrange
		get := stubDockerRunCapture(t, client)
		fakeOf(client).stream = func(w io.Writer, args ...string) error {
			_, err := io.WriteString(w, "2\n")
			return err
		}
		t.Cleanup(func() { fakeOf(client).stream = nil })

		// Act
		cpus, err := client.CPUs()

		// Assert
		require.NoError(t, err)
		assert.Equal(t, 2, cpus)
		assert.Empty(t, get(), "never reads the output mixed with stderr")
	})

	for _, tc := range []struct {
		name    string
		output  string
		err     error
		wantErr string
	}{
		{
			name:    "an unreachable daemon is an error",
			err:     errors.New("stub: daemon down"),
			wantErr: "read Docker's CPU count: stub: daemon down",
		},
		{
			name:    "a non-number is an error",
			output:  "example\n",
			wantErr: `unexpected Docker CPU count "example"`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			stubDockerRunFixed(t, client, tc.output, tc.err)

			// Act
			_, err := client.CPUs()

			// Assert
			require.EqualError(t, err, tc.wantErr)
		})
	}
}
