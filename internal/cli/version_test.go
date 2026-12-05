package cli

import (
	"errors"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/infra/buildinfo"
	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox/microsandboxtest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errNotFound = errors.New("not found")

func Test_writeVersion(t *testing.T) {
	origVersion := buildinfo.Version
	origCommit := buildinfo.Commit
	origBuildDate := buildinfo.BuildDate
	origInstallMethod := buildinfo.InstallMethod
	t.Cleanup(func() {
		buildinfo.Version = origVersion
		buildinfo.Commit = origCommit
		buildinfo.BuildDate = origBuildDate
		buildinfo.InstallMethod = origInstallMethod
	})
	stubDocker(t, &dockertest.Fake{VersionFn: func() (string, error) { return "", errNotFound }})
	stubMicrosandbox(t, &microsandboxtest.Fake{VersionFn: func() (string, error) { return "", errNotFound }})

	t.Run("no metadata", func(t *testing.T) {
		// Arrange
		buildinfo.Version = "dev"
		buildinfo.Commit = ""
		buildinfo.BuildDate = ""
		buildinfo.InstallMethod = ""

		buf := iostreamstest.StubOut(t)

		// Act
		err := writeVersion()

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "agentic version dev\n", buf.String())
	})

	t.Run("runtime versions in their own section", func(t *testing.T) {
		// Arrange
		buildinfo.Version = "1.2.3"
		buildinfo.Commit = "a1b2c3d"
		buildinfo.BuildDate = ""
		buildinfo.InstallMethod = ""
		stubDocker(t, &dockertest.Fake{VersionFn: func() (string, error) { return "29.9.0", nil }})

		buf := iostreamstest.StubOut(t)

		// Act
		err := writeVersion()

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "agentic version 1.2.3\n\ncommit:  a1b2c3d\n\ndocker:  29.9.0\n", buf.String())
	})
}

func Test_versionExtras(t *testing.T) {
	// Arrange
	origCommit := buildinfo.Commit
	origBuildDate := buildinfo.BuildDate
	origInstallMethod := buildinfo.InstallMethod
	t.Cleanup(func() {
		buildinfo.Commit = origCommit
		buildinfo.BuildDate = origBuildDate
		buildinfo.InstallMethod = origInstallMethod
	})
	buildinfo.Commit = "a1b2c3d"
	buildinfo.InstallMethod = "make"
	buildinfo.BuildDate = "2026-05-18"

	// Act
	fields := versionExtras()

	// Assert
	expected := buildDetail{
		commit:    "a1b2c3d",
		builtBy:   "make",
		builtDate: "2026-05-18",
	}
	assert.Equal(t, expected, fields)
}

func Test_runtimeVersions(t *testing.T) {
	// Arrange
	stubDocker(t, &dockertest.Fake{VersionFn: func() (string, error) { return "29.9.0", nil }})
	stubMicrosandbox(t, &microsandboxtest.Fake{VersionFn: func() (string, error) { return "0.2.6", nil }})

	// Act
	fields := runtimeVersions()

	// Assert
	expected := runtimeDetail{
		docker:       "29.9.0",
		microsandbox: "0.2.6",
	}
	assert.Equal(t, expected, fields)
}
