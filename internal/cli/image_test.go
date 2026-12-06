package cli

import (
	"fmt"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams/iostreamstest"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker/dockertest"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var builtInfo = &docker.ImageInfo{
	Image:     "agentic-claude",
	Namespace: "agentic",
	Tool:      "claude",
	ID:        "a1b2c3d4e5f6",
	Version:   "1.2.3",
	Base:      "node:24",
	Built:     "2026-05-01",
	Size:      "512MB",
}

func Test_runImageList(t *testing.T) {
	// Keep the repo's own .agenticrc.toml out of the test
	t.Chdir(t.TempDir())

	t.Run("without --all lists the project's namespace", func(t *testing.T) {
		// Arrange
		var got []docker.ImageFilter
		stubDocker(t, &dockertest.Fake{ListAllImagesFn: func(filters ...docker.ImageFilter) ([]*docker.ImageInfo, error) {
			got = filters
			return []*docker.ImageInfo{builtInfo}, nil
		}})

		// Act
		out := iostreamstest.CaptureOut(t, func() {
			err := runImageList(imageListCmd, []string{})
			require.NoError(t, err)
		})

		// Assert
		assert.Equal(t, []docker.ImageFilter{docker.NamespaceFilter("agentic")}, got)
		assert.Regexp(t, `claude\s+agentic\s+1\.2\.3`, out)
	})

	for _, cmd := range []*cobra.Command{imageListCmd, imagesCmd} {
		t.Run(cmd.Name()+" with --all lists every namespace", func(t *testing.T) {
			// Arrange
			got := []docker.ImageFilter{"unset"}
			stubDocker(t, &dockertest.Fake{ListAllImagesFn: func(filters ...docker.ImageFilter) ([]*docker.ImageInfo, error) {
				got = filters
				return nil, nil
			}})
			stubFlag(t, cmd, "all", "true")

			// Act
			err := runImageList(cmd, []string{})

			// Assert
			require.NoError(t, err)
			assert.Empty(t, got)
		})
	}
}

func Test_runImageTable(t *testing.T) {
	t.Run("results are sorted by tool, then namespace", func(t *testing.T) {
		// Arrange
		opencode := &docker.ImageInfo{Image: "agentic-opencode", Namespace: "agentic", Tool: "opencode", Version: "0.1.0"}
		workClaude := &docker.ImageInfo{Image: "work-claude", Namespace: "work", Tool: "claude"}
		stubDocker(t, &dockertest.Fake{ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
			return []*docker.ImageInfo{opencode, workClaude, builtInfo}, nil
		}})

		// Act
		out := iostreamstest.CaptureOut(t, func() {
			err := runImageTable("")
			require.NoError(t, err)
		})

		// Assert
		assert.Regexp(t, `(?s)claude\s+agentic.*claude\s+work.*opencode`, out)
	})

	t.Run("docker error propagates", func(t *testing.T) {
		// Arrange
		stubDocker(t, &dockertest.Fake{ListAllImagesFn: func(...docker.ImageFilter) ([]*docker.ImageInfo, error) {
			return nil, fmt.Errorf("docker daemon not running")
		}})

		// Act
		err := runImageTable("")

		// Assert
		require.Error(t, err)
		assert.Contains(t, err.Error(), "docker daemon not running")
	})
}

func Test_writeImageTable(t *testing.T) {
	t.Run("shows each image with its namespace", func(t *testing.T) {
		// Act
		out := iostreamstest.CaptureOut(t, func() {
			err := writeImageTable("agentic", []*docker.ImageInfo{builtInfo})
			require.NoError(t, err)
		})

		// Assert
		assert.Regexp(t, `TOOL\s+NAMESPACE\s+VERSION\s+BASE\s+BUILT\s+SIZE`, out)
		assert.Regexp(t, `claude\s+agentic\s+1\.2\.3\s+node:24\s+2026-05-01\s+512MB`, out)
	})

	for _, tc := range []struct {
		name      string
		namespace string
		want      string
	}{
		{
			name:      "empty names the namespace",
			namespace: "agentic",
			want:      "agentic: no images found in namespace \"agentic\"\n",
		},
		{name: "empty in every namespace says so", want: "agentic: no images found\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			logs := iostreamstest.StubErr(t)

			// Act
			err := writeImageTable(tc.namespace, nil)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, logs.String())
		})
	}

	t.Run("truncates long base field", func(t *testing.T) {
		// Arrange
		longBase := "node@24,java@21,dotnet@9,go@1.26.3,extra@1,another@2"

		// Act
		out := iostreamstest.CaptureOut(t, func() {
			err := writeImageTable("agentic", []*docker.ImageInfo{{
				Image: "agentic-claude", Namespace: "agentic", Tool: "claude",
				Version: "1.0", Base: longBase, Built: "2026-05-01", Size: "1GB",
			}})
			require.NoError(t, err)
		})

		// Assert
		assert.Contains(t, out, "...")
		assert.NotContains(t, out, longBase)
	})
}

func Test_truncate(t *testing.T) {
	t.Run("short string unchanged", func(t *testing.T) {
		// Act
		result := truncate("node@24", baseMaxLength)

		// Assert
		assert.Equal(t, "node@24", result)
	})

	t.Run("long string truncated with ellipsis", func(t *testing.T) {
		// Arrange
		long := "node@24,java@21,dotnet@9,go@1.26,extra@1,another@2,more@3"

		// Act
		result := truncate(long, baseMaxLength)

		// Assert
		assert.Len(t, result, baseMaxLength+3)
		assert.LessOrEqual(t, len(result), baseMaxLength+3)
		assert.Contains(t, result, "...")
	})
}

func Test_runImagePrune(t *testing.T) {
	// Arrange
	logBuf := iostreamstest.StubErr(t)
	pruned := false
	stubDocker(t, &dockertest.Fake{PruneImagesFn: func() (string, error) {
		pruned = true
		return "", nil
	}})

	// Act
	err := runImagePrune(imagePruneCmd, nil)

	// Assert
	require.NoError(t, err)
	assert.True(t, pruned)
	assert.Contains(t, logBuf.String(), "agentic: removing dangling images")
}
