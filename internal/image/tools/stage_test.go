package tools

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func Test_buildToolStage(t *testing.T) {
	install := Install{
		URL:      "https://example.test/install.sh",
		Checksum: "test-checksum",
	}

	t.Run("installs as root, then switches to the tool user", func(t *testing.T) {
		// Act
		result := renderStage(buildToolStage("example", "base", BuildConfig{Install: install}, ImageInfo{}))

		// Assert
		assert.Contains(t, result, "ARG EXAMPLE_INSTALL_CHECKSUM=test-checksum")
		assert.Less(t, strings.Index(result, "bash /tmp/example_install.sh"), strings.Index(result, "USER example"))
		assert.NotContains(t, result, "apt-get")
		assert.NotContains(t, result, "mkdir -p /home/example")
	})

	t.Run("installs as the tool user with its PATH dirs", func(t *testing.T) {
		// Arrange
		userInstall := install
		userInstall.AsUser = true
		b := BuildConfig{
			Install:  userInstall,
			PathDirs: []string{"/home/example/.local/bin"},
		}

		// Act
		result := renderStage(buildToolStage("example", "base", b, ImageInfo{}))

		// Assert
		user := strings.Index(result, "USER example")
		path := strings.Index(result, "ENV PATH=/home/example/.local/bin:${PATH}")
		run := strings.Index(result, "bash /tmp/example_install.sh")
		assert.Less(t, user, path)
		assert.Less(t, path, run)
		assert.Equal(t, 1, strings.Count(result, "USER example"))
	})

	t.Run("renders packages, build args, after steps, home dirs and env", func(t *testing.T) {
		// Arrange
		fullInstall := install
		fullInstall.Args = []string{"--quiet"}
		fullInstall.BuildArgs = []Env{{Key: "EXAMPLE_MODE", Value: "1"}}
		fullInstall.After = []string{"ln -s /opt/example /usr/local/bin/example"}
		b := BuildConfig{
			Install:        fullInstall,
			AptPackages:    []string{"ripgrep"},
			HomeDirs:       []string{".example", ".config/example"},
			Env:            []Env{{Key: "EXAMPLE_NO_UPDATE", Value: "1"}},
			VersionCommand: "example --version",
		}

		// Act
		result := renderStage(buildToolStage("example", "base", b, ImageInfo{}))

		// Assert
		assert.Contains(t, result, "ripgrep")
		assert.Contains(t, result, "ARG EXAMPLE_MODE=1")
		assert.Contains(t, result, "bash /tmp/example_install.sh --quiet")
		assert.Contains(t, result, "ln -s /opt/example /usr/local/bin/example")
		assert.Contains(t, result, "RUN mkdir -p /home/example/.example /home/example/.config/example")
		assert.Contains(t, result, "ENV EXAMPLE_NO_UPDATE=1")
		assert.Contains(t, result, "example --version")
		assert.Less(t, strings.Index(result, "USER example"), strings.Index(result, "RUN mkdir -p /home/example"))
	})
}
