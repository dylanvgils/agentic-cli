package cli

import (
	"fmt"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox/microsandboxtest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_listNamespaces(t *testing.T) {
	t.Run("prints unique namespaces sorted alphabetically", func(t *testing.T) {
		// Arrange
		stubDocker(t, &dockertest.Fake{ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
			return []*docker.ImageInfo{
				{Namespace: "work", Tool: "claude"},
				{Namespace: "agentic", Tool: "claude"},
			}, nil
		}})

		// Act
		out := iostreamstest.CaptureOut(t, func() {
			err := listNamespaces()
			require.NoError(t, err)
		})

		// Assert
		assert.Less(t, strings.Index(out, "agentic"), strings.Index(out, "work"))
	})

	t.Run("empty prints no-images message", func(t *testing.T) {
		// Arrange
		stubDocker(t, &dockertest.Fake{ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
			return nil, nil
		}})
		logs := iostreamstest.StubErr(t)

		// Act
		err := listNamespaces()

		// Assert
		require.NoError(t, err)
		assert.Contains(t, logs.String(), "no agentic images found")
	})

	t.Run("docker error propagates", func(t *testing.T) {
		// Arrange
		stubDocker(t, &dockertest.Fake{ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
			return nil, fmt.Errorf("docker daemon not running")
		}})

		// Act
		err := listNamespaces()

		// Assert
		require.Error(t, err)
		assert.Contains(t, err.Error(), "docker daemon not running")
	})
}

func Test_runNamespacesPrune(t *testing.T) {
	// Keep the repo's own .agenticrc.toml out of the test
	t.Chdir(t.TempDir())
	// Keep the host's data and msb images out of the test
	home := t.TempDir()
	stubToolHome(t, home)
	stubMicrosandbox(t, &microsandboxtest.Fake{})

	stubFlag(t, namespacePruneCmd, "namespace", "agentic")
	oneImage := func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
		return []*docker.ImageInfo{{Image: "agentic-claude", Namespace: "agentic", Tool: "claude"}}, nil
	}

	t.Run("confirmed y removes the resolved namespace's images", func(t *testing.T) {
		// Arrange
		var firstFilters []docker.ImageFilter
		var cleaned []string
		stubDocker(t, &dockertest.Fake{
			ListAllImagesFn: func(filters ...docker.ImageFilter) ([]*docker.ImageInfo, error) {
				if firstFilters == nil {
					firstFilters = filters
				}
				return oneImage()
			},
			CleanImageFn: func(image string) error { cleaned = append(cleaned, image); return nil },
		})
		iostreamstest.StubIn(t, "y\n")
		logBuf := iostreamstest.StubErr(t)

		// Act
		err := runNamespacePrune(namespacePruneCmd, nil)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []docker.ImageFilter{docker.NamespaceFilter("agentic")}, firstFilters)
		assert.Equal(t, []string{"agentic-claude-dockerd", "agentic-claude"}, cleaned)
		assert.Contains(t, logBuf.String(), "agentic: removing 1 image(s): agentic/claude\n=> agentic/claude\n")
	})

	t.Run("goes on after an image that can't be removed", func(t *testing.T) {
		// Arrange
		var cleaned []string
		stubDocker(t, &dockertest.Fake{
			ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
				var images []*docker.ImageInfo
				for _, tool := range []string{"claude", "copilot", "pi"} {
					images = append(images, &docker.ImageInfo{
						Image:     "agentic-" + tool,
						Namespace: "agentic",
						Tool:      tool,
					})
				}
				return images, nil
			},
			CleanImageFn: func(image string) error {
				if image == "agentic-copilot" {
					return fmt.Errorf("remove failed")
				}
				cleaned = append(cleaned, image)
				return nil
			},
		})
		iostreamstest.StubIn(t, "y\n")
		iostreamstest.StubErr(t)

		// Act
		err := runNamespacePrune(namespacePruneCmd, nil)

		// Assert
		require.EqualError(t, err, "removal failed for agentic/copilot")
		assert.Equal(t, []string{
			"agentic-claude-dockerd",
			"agentic-claude",
			"agentic-copilot-dockerd",
			"agentic-pi-dockerd",
			"agentic-pi",
		}, cleaned)
	})

	t.Run("keeps an image an active run uses", func(t *testing.T) {
		// Arrange
		var cleaned []string
		stubDocker(t, &dockertest.Fake{
			ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
				return []*docker.ImageInfo{
					{
						Image:     "agentic-claude",
						Namespace: "agentic",
						Tool:      "claude",
					},
					{
						Image:     "agentic-copilot",
						Namespace: "agentic",
						Tool:      "copilot",
					},
				}, nil
			},
			ListRunningContainersFn: func() ([]*docker.ContainerInfo, error) {
				return []*docker.ContainerInfo{{Name: "agentic-claude-abc", Image: "agentic-claude"}}, nil
			},
			CleanImageFn: func(image string) error { cleaned = append(cleaned, image); return nil },
		})
		iostreamstest.StubIn(t, "y\n")
		logBuf := iostreamstest.StubErr(t)

		// Act
		err := runNamespacePrune(namespacePruneCmd, nil)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"agentic-copilot-dockerd", "agentic-copilot"}, cleaned)
		assert.Contains(t, logBuf.String(), "=> agentic/claude (in use, kept)\n=> agentic/copilot\n")
	})

	t.Run("keeps an image a running VM uses on every runtime", func(t *testing.T) {
		// Arrange
		var cleaned []string
		recordClean := func(image string) error { cleaned = append(cleaned, image); return nil }
		stubDocker(t, &dockertest.Fake{
			ListAllImagesFn: oneImage,
			CleanImageFn:    recordClean,
		})
		stubMicrosandbox(t, &microsandboxtest.Fake{
			ListRunningFn: func() ([]*microsandbox.Sandbox, error) {
				return []*microsandbox.Sandbox{{Image: "agentic-claude", Tool: "claude"}}, nil
			},
			CleanImageFn: recordClean,
		})
		iostreamstest.StubIn(t, "y\n")
		logBuf := iostreamstest.StubErr(t)

		// Act
		err := runNamespacePrune(namespacePruneCmd, nil)

		// Assert
		require.NoError(t, err)
		assert.Empty(t, cleaned)
		assert.Contains(t, logBuf.String(), "=> agentic/claude (in use, kept)\n")
	})

	t.Run("declined n removes nothing", func(t *testing.T) {
		// Arrange
		var cleanCalled bool
		stubDocker(t, &dockertest.Fake{
			ListAllImagesFn: oneImage,
			CleanImageFn:    func(string) error { cleanCalled = true; return nil },
		})
		iostreamstest.StubIn(t, "n\n")
		errLog := iostreamstest.StubErr(t)

		// Act
		err := runNamespacePrune(namespacePruneCmd, nil)

		// Assert
		require.NoError(t, err)
		assert.False(t, cleanCalled)
		assert.Contains(t, errLog.String(), "agentic: nothing removed")
	})

	t.Run("empty namespace says so without prompting", func(t *testing.T) {
		// Arrange
		stubDocker(t, &dockertest.Fake{
			ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) { return nil, nil },
		})
		logBuf := iostreamstest.StubErr(t)

		// Act
		err := runNamespacePrune(namespacePruneCmd, nil)

		// Assert
		require.NoError(t, err)
		assert.Contains(t, logBuf.String(), `agentic: no images found in namespace "agentic"`)
		assert.NotContains(t, logBuf.String(), "[y/N]")
	})

	t.Run("list error propagates", func(t *testing.T) {
		// Arrange
		stubDocker(t, &dockertest.Fake{ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
			return nil, fmt.Errorf("docker daemon not running")
		}})

		// Act
		err := runNamespacePrune(namespacePruneCmd, nil)

		// Assert
		require.ErrorContains(t, err, "docker daemon not running")
	})
}

func Test_uniqueNamespaces(t *testing.T) {
	// Arrange
	images := []*docker.ImageInfo{
		{Namespace: "work"},
		{Namespace: ""},
		{Namespace: "agentic"},
		{Namespace: "work"},
	}

	// Act
	namespaces := uniqueNamespaces(images)

	// Assert - first-seen order, no empty or repeated names
	assert.Equal(t, []string{"work", "agentic"}, namespaces)
}
