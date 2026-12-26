package cli

import (
	"cmp"
	"errors"
	"fmt"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox/microsandboxtest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_runVolumeCreate(t *testing.T) {
	t.Run("creates the volume and says so", func(t *testing.T) {
		// Arrange
		var got string
		stubDocker(t, &dockertest.Fake{CreateVolumeFn: func(name, _ string, _ platform.User) error {
			got = name
			return nil
		}})
		logBuf := iostreamstest.StubErr(t)

		// Act
		err := runVolumeCreate(volumeCreateCmd, []string{"maven"})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "maven", got)
		assert.Equal(t, "agentic: created volume maven\n", logBuf.String())
	})

	t.Run("error propagates", func(t *testing.T) {
		// Arrange
		stubDocker(t, &dockertest.Fake{CreateVolumeFn: func(string, string, platform.User) error {
			return fmt.Errorf("docker daemon not running")
		}})

		// Act
		err := runVolumeCreate(volumeCreateCmd, []string{"maven"})

		// Assert
		assert.ErrorContains(t, err, "docker daemon not running")
	})
}

func Test_runVolumeList(t *testing.T) {
	stubMicrosandbox(t, &microsandboxtest.Fake{})

	t.Run("lists the volumes in a table", func(t *testing.T) {
		// Arrange
		stubDocker(t, &dockertest.Fake{ListVolumeNamesFn: func() ([]string, error) { return []string{"maven", "npm"}, nil }})
		stubMicrosandbox(t, &microsandboxtest.Fake{
			ListVolumeNamesFn: func() ([]string, error) { return []string{"gradle"}, nil },
		})
		var err error

		// Act
		logs := iostreamstest.CaptureOut(t, func() { err = runVolumeList(volumeListCmd, nil) })

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "NAME    RUNTIME\nmaven   docker\nnpm     docker\ngradle  microsandbox\n", logs)
	})

	t.Run("no volumes says so on stderr", func(t *testing.T) {
		// Arrange
		stubDocker(t, &dockertest.Fake{ListVolumeNamesFn: func() ([]string, error) { return nil, nil }})
		errLog := iostreamstest.StubErr(t)
		var err error

		// Act
		logs := iostreamstest.CaptureOut(t, func() { err = runVolumeList(volumeListCmd, nil) })

		// Assert
		require.NoError(t, err)
		assert.Empty(t, logs)
		assert.Equal(t, "agentic: no agentic-managed volumes found\n", errLog.String())
	})

	t.Run("error propagates", func(t *testing.T) {
		// Arrange
		stubDocker(t, &dockertest.Fake{ListVolumeNamesFn: func() ([]string, error) {
			return nil, fmt.Errorf("docker daemon not running")
		}})

		// Act
		err := runVolumeList(volumeListCmd, nil)

		// Assert
		assert.ErrorContains(t, err, "docker daemon not running")
	})
}

func Test_runVolumeRemove(t *testing.T) {
	stubMicrosandbox(t, &microsandboxtest.Fake{})

	t.Run("named removes the volume and says so", func(t *testing.T) {
		// Arrange
		stubDocker(t, &dockertest.Fake{ListVolumeNamesFn: func() ([]string, error) { return []string{"maven"}, nil }})
		var got string
		stubDocker(t, &dockertest.Fake{RemoveVolumeFn: func(name string) error { got = name; return nil }})
		logBuf := iostreamstest.StubErr(t)

		// Act
		err := runVolumeRemove(volumeRemoveCmd, []string{"maven"})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "maven", got)
		assert.Equal(t, "agentic: removed volume maven\n", logBuf.String())
	})

	t.Run("named error propagates", func(t *testing.T) {
		// Arrange
		stubDocker(t, &dockertest.Fake{ListVolumeNamesFn: func() ([]string, error) { return nil, nil }})

		// Act
		err := runVolumeRemove(volumeRemoveCmd, []string{"maven"})

		// Assert
		assert.ErrorContains(t, err, "not an agentic-managed volume")
	})

	t.Run("no name without volumes says so", func(t *testing.T) {
		// Arrange
		stubDocker(t, &dockertest.Fake{ListVolumeNamesFn: func() ([]string, error) { return nil, nil }})
		logBuf := iostreamstest.StubErr(t)

		// Act
		err := runVolumeRemove(volumeRemoveCmd, nil)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "agentic: no agentic-managed volumes found\n", logBuf.String())
	})

	t.Run("no name confirmed y removes every runtime's volumes", func(t *testing.T) {
		// Arrange
		logBuf := iostreamstest.StubErr(t)
		stubDocker(t, &dockertest.Fake{ListVolumeNamesFn: func() ([]string, error) { return []string{"maven"}, nil }})
		var removed []string
		stubDocker(t, &dockertest.Fake{
			RemoveVolumeFn: func(name string) error { removed = append(removed, "docker "+name); return nil },
		})
		stubMicrosandbox(t, &microsandboxtest.Fake{
			ListVolumeNamesFn: func() ([]string, error) { return []string{"gradle"}, nil },
			RemoveVolumeFn:    func(name string) error { removed = append(removed, "msb "+name); return nil },
		})
		iostreamstest.StubIn(t, "y\n")

		// Act
		err := runVolumeRemove(volumeRemoveCmd, nil)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"docker maven", "msb gradle"}, removed)
		assert.Contains(t, logBuf.String(), "   gradle (microsandbox)\n")
		assert.Contains(t, logBuf.String(), "agentic: removing 2 volume(s)")
	})

	t.Run("no name declined lists the volumes before the prompt and removes nothing", func(t *testing.T) {
		// Arrange
		stubDocker(t, &dockertest.Fake{
			ListVolumeNamesFn: func() ([]string, error) { return []string{"gradle", "maven"}, nil },
		})
		var removeCalled bool
		stubDocker(t, &dockertest.Fake{RemoveVolumeFn: func(string) error { removeCalled = true; return nil }})
		iostreamstest.StubIn(t, "n\n")
		logBuf := iostreamstest.StubErr(t)

		// Act
		err := runVolumeRemove(volumeRemoveCmd, nil)

		// Assert - list and prompt share stderr, list first
		require.NoError(t, err)
		assert.False(t, removeCalled)
		assert.Equal(t, "agentic: volumes to remove:\n   gradle\n   maven\nagentic: remove all agentic-managed volumes? [y/N] agentic: nothing removed\n", logBuf.String())
	})

	for _, tc := range []struct {
		name      string
		listErr   error
		removeErr error
	}{
		{name: "list", listErr: fmt.Errorf("docker daemon not running")},
		{name: "remove", removeErr: fmt.Errorf("remove failed")},
	} {
		t.Run("no name "+tc.name+" error propagates", func(t *testing.T) {
			// Arrange
			stubDocker(t, &dockertest.Fake{ListVolumeNamesFn: func() ([]string, error) { return []string{"maven"}, tc.listErr }})
			stubDocker(t, &dockertest.Fake{RemoveVolumeFn: func(string) error { return tc.removeErr }})
			iostreamstest.StubIn(t, "y\n")
			iostreamstest.StubErr(t)

			// Act
			err := runVolumeRemove(volumeRemoveCmd, nil)

			// Assert
			assert.ErrorIs(t, err, cmp.Or(tc.listErr, tc.removeErr))
		})
	}
}

func Test_newVolumeService(t *testing.T) {
	// Arrange
	stubDocker(t, &dockertest.Fake{ListVolumeNamesFn: func() ([]string, error) { return nil, nil }})
	stubMicrosandbox(t, &microsandboxtest.Fake{
		AvailableFn:       func() error { return errors.New("msb not found on PATH") },
		ListVolumeNamesFn: func() ([]string, error) { return []string{"gradle"}, nil },
	})

	// Act
	all, err := newVolumeService().List()

	// Assert - msb isn't installed, so its volumes are left out
	require.NoError(t, err)
	assert.Empty(t, all)
}
