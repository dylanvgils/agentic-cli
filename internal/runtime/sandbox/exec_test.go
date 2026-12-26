package sandbox

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dylanvgils/agentic-cli/internal/infra/cmdlog"
)

// errTestNotFound is the NotFound error of testExec.
var errTestNotFound = errors.New("example-cli not found")

func TestExec_Run(t *testing.T) {
	t.Run("returns only stdout", func(t *testing.T) {
		// Arrange
		stubBinary(t, `printf '%s\n' "$@"; echo noise >&2`)

		// Act
		out, err := testExec(cmdlog.New()).Run("images", "--quiet")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "images\n--quiet\n", out)
	})

	t.Run("returns both streams in the error on failure", func(t *testing.T) {
		// Arrange
		stubBinary(t, `echo boom >&2; echo step; exit 1`)

		// Act
		out, err := testExec(cmdlog.New()).Run("load")

		// Assert
		require.EqualError(t, err, "example-cli [load]: exit status 1\nstep\nboom\n")
		assert.Empty(t, out)
	})
}

func TestExec_RunWithStdin(t *testing.T) {
	// Arrange
	stubBinary(t, `printf '%s\n' "$@"; cat`)

	// Act
	out, err := testExec(cmdlog.New()).RunWithStdin(strings.NewReader("tar"), "load")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "load\ntar", out)
}

func TestExec_RunCombined(t *testing.T) {
	t.Run("returns both streams in order", func(t *testing.T) {
		// Arrange
		stubBinary(t, `echo first >&2; echo second; echo third >&2`)

		// Act
		out, err := testExec(cmdlog.New()).RunCombined("logs", "example")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "first\nsecond\nthird\n", out)
	})

	t.Run("returns both streams in the error on failure", func(t *testing.T) {
		// Arrange
		stubBinary(t, `echo boom >&2; echo step; exit 1`)

		// Act
		_, err := testExec(cmdlog.New()).RunCombined("logs", "example")

		// Assert
		assert.EqualError(t, err, "example-cli [logs example]: exit status 1\nboom\nstep\n")
	})
}

func TestExec_Attached(t *testing.T) {
	// Arrange
	stubBinary(t, `echo "$EXAMPLE_TOKEN"`)
	var out strings.Builder

	// Act
	err := testExec(cmdlog.New()).Attached(&out, []string{"EXAMPLE_TOKEN=test-secret"}, "run", "img")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "test-secret\n", out.String())
}

func TestExec_Stream(t *testing.T) {
	t.Run("writes stdout to the writer", func(t *testing.T) {
		// Arrange
		stubBinary(t, `printf '%s\n' "$@"; echo noise >&2`)
		var out strings.Builder

		// Act
		err := testExec(cmdlog.New()).Stream(&out, "save", "img")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "save\nimg\n", out.String())
	})

	t.Run("returns stderr in the error on failure", func(t *testing.T) {
		// Arrange
		stubBinary(t, `echo boom >&2; exit 1`)
		var out strings.Builder

		// Act
		err := testExec(cmdlog.New()).Stream(&out, "save", "img")

		// Assert
		assert.ErrorContains(t, err, "boom")
	})
}

func TestExec_missingBinary(t *testing.T) {
	e := testExec(cmdlog.New())

	for _, tc := range []struct {
		name string
		call func() error
	}{
		{
			name: "run",
			call: func() error {
				_, err := e.Run("images")
				return err
			},
		},
		{
			name: "run combined",
			call: func() error {
				_, err := e.RunCombined("logs", "example")
				return err
			},
		},
		{
			name: "attached",
			call: func() error { return e.Attached(&strings.Builder{}, nil, "run", "img") },
		},
		{
			name: "stream",
			call: func() error { return e.Stream(&strings.Builder{}, "save", "img") },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			t.Setenv("PATH", t.TempDir())

			// Act
			err := tc.call()

			// Assert
			require.ErrorIs(t, err, errTestNotFound)
		})
	}
}

func TestExec_records(t *testing.T) {
	// Arrange
	stubBinary(t, `exit 3`)
	path := filepath.Join(t.TempDir(), "commands.jsonl")
	log := cmdlog.New()
	require.NoError(t, log.Open(path))
	t.Cleanup(func() { log.Close() }) //nolint:errcheck

	// Act
	err := testExec(log).Attached(&strings.Builder{}, []string{
		"EXAMPLE_TOKEN=test-secret",
	}, "run", "--env=API_KEY=test-secret", "img")

	// Assert
	require.Error(t, err)
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(got), `"command":"example-cli","args":["run","--env=API_KEY=***","img"],"exit_code":3`)
	assert.NotContains(t, string(got), "test-secret")
}

// testExec returns an Exec for the example-cli binary stubBinary writes.
func testExec(log *cmdlog.Log) Exec {
	return Exec{
		Bin:      "example-cli",
		NotFound: errTestNotFound,
		Log:      log,
	}
}

// stubBinary writes a shell script named example-cli to a temp dir and prepends it to PATH.
func stubBinary(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "example-cli")
	require.NoError(t, os.WriteFile(bin, []byte("#!/bin/sh\n"+script+"\n"), 0o755))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}
