package volumes

import (
	"errors"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_Service_List(t *testing.T) {
	t.Run("returns docker volumes then msb volumes", func(t *testing.T) {
		// Arrange
		svc := New(&dockertest.Fake{
			ListVolumeNamesFn: namesFunc("maven"),
		}, msbRuntime(&fakeStore{
			listVolumeNames: namesFunc("gradle"),
		}))

		// Act
		volumes, err := svc.List()

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []Volume{
			{Name: "maven", Runtime: sandbox.RuntimeDocker},
			{Name: "gradle", Runtime: sandbox.RuntimeMicrosandbox},
		}, volumes)
	})

	t.Run("returns a docker listing error", func(t *testing.T) {
		// Arrange
		svc := New(&dockertest.Fake{
			ListVolumeNamesFn: func() ([]string, error) { return nil, errors.New("daemon down") },
		}, msbRuntime(&fakeStore{}))

		// Act
		_, err := svc.List()

		// Assert
		assert.ErrorContains(t, err, "daemon down")
	})

	t.Run("skips another runtime that can't list its volumes", func(t *testing.T) {
		// Arrange
		logs := iostreamstest.StubErr(t)
		svc := New(&dockertest.Fake{
			ListVolumeNamesFn: namesFunc("maven"),
		}, msbRuntime(&fakeStore{
			listVolumeNames: func() ([]string, error) { return nil, errors.New("boom") },
		}))

		// Act
		volumes, err := svc.List()

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []Volume{{Name: "maven", Runtime: sandbox.RuntimeDocker}}, volumes)
		assert.Contains(t, logs.String(), "skipped microsandbox volumes: boom")
	})
}

func Test_Service_RemoveAll(t *testing.T) {
	t.Run("removes each volume from its runtime and reports it", func(t *testing.T) {
		// Arrange
		logs := iostreamstest.StubErr(t)
		var removed []string
		d := &dockertest.Fake{RemoveVolumeFn: func(n string) error { removed = append(removed, "docker "+n); return nil }}
		m := msbRuntime(&fakeStore{removeVolume: func(n string) error { removed = append(removed, "msb "+n); return nil }})
		vols := []Volume{
			{Name: "maven", Runtime: sandbox.RuntimeDocker},
			{Name: "gradle", Runtime: sandbox.RuntimeMicrosandbox},
		}

		// Act
		err := New(d, m).RemoveAll(vols)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"docker maven", "msb gradle"}, removed)
		assert.Equal(t, "=> deleted: maven\n=> deleted: gradle (microsandbox)\n", logs.String())
	})

	t.Run("a failed volume is named in the error, and the others are still removed", func(t *testing.T) {
		// Arrange
		logs := iostreamstest.StubErr(t)
		d := &dockertest.Fake{RemoveVolumeFn: func(name string) error {
			if name == "maven" {
				return errors.New("in use")
			}
			return nil
		}}
		vols := []Volume{
			{Name: "gradle", Runtime: sandbox.RuntimeDocker},
			{Name: "maven", Runtime: sandbox.RuntimeDocker},
			{Name: "npm", Runtime: sandbox.RuntimeDocker},
		}

		// Act
		err := New(d, msbRuntime(&fakeStore{})).RemoveAll(vols)

		// Assert
		require.EqualError(t, err, "removal failed for maven")
		assert.Equal(t, "=> deleted: gradle\nagentic: warning: maven: in use\n=> deleted: npm\n", logs.String())
	})
}

func Test_Service_RemoveNamed(t *testing.T) {
	t.Run("removes the volume from every runtime that holds it", func(t *testing.T) {
		// Arrange
		var removed []string
		d := &dockertest.Fake{
			ListVolumeNamesFn: namesFunc("maven", "gradle"),
			RemoveVolumeFn:    func(n string) error { removed = append(removed, "docker "+n); return nil },
		}
		m := msbRuntime(&fakeStore{
			listVolumeNames: namesFunc("maven"),
			removeVolume:    func(n string) error { removed = append(removed, "msb "+n); return nil },
		})

		// Act
		err := New(d, m).RemoveNamed("maven")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"docker maven", "msb maven"}, removed)
	})

	t.Run("returns an error when no runtime holds it", func(t *testing.T) {
		// Act
		err := New(&dockertest.Fake{}, msbRuntime(&fakeStore{})).RemoveNamed("maven")

		// Assert
		assert.EqualError(t, err, "'maven' is not an agentic-managed volume")
	})

	t.Run("a runtime that fails doesn't stop the others", func(t *testing.T) {
		// Arrange
		iostreamstest.StubErr(t)
		var removed []string
		d := &dockertest.Fake{
			ListVolumeNamesFn: namesFunc("maven"),
			RemoveVolumeFn:    func(string) error { return errors.New("in use") },
		}
		m := msbRuntime(&fakeStore{
			listVolumeNames: namesFunc("maven"),
			removeVolume:    func(n string) error { removed = append(removed, n); return nil },
		})
		svc := New(d, m)

		// Act
		err := svc.RemoveNamed("maven")

		// Assert
		require.EqualError(t, err, "removal failed for maven")
		assert.Equal(t, []string{"maven"}, removed)
	})

	t.Run("returns a remove error", func(t *testing.T) {
		// Arrange
		d := &dockertest.Fake{
			ListVolumeNamesFn: namesFunc("maven"),
			RemoveVolumeFn:    func(string) error { return errors.New("in use") },
		}

		// Act
		err := New(d, msbRuntime(&fakeStore{})).RemoveNamed("maven")

		// Assert
		assert.ErrorContains(t, err, "in use")
	})
}

func Test_Service_remove(t *testing.T) {
	// Act
	err := New(&dockertest.Fake{}).remove(Volume{Name: "maven", Runtime: sandbox.RuntimeMicrosandbox})

	// Assert
	assert.EqualError(t, err, `unknown volume runtime "microsandbox"`)
}

func Test_named(t *testing.T) {
	// Act
	volumes := named([]string{"npm", "gradle", "maven"}, sandbox.RuntimeMicrosandbox)

	// Assert
	assert.Equal(t, []Volume{
		{Name: "gradle", Runtime: sandbox.RuntimeMicrosandbox},
		{Name: "maven", Runtime: sandbox.RuntimeMicrosandbox},
		{Name: "npm", Runtime: sandbox.RuntimeMicrosandbox},
	}, volumes)
}
