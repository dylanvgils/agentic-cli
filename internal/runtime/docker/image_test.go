package docker

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/infra/buildinfo"
	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const fullImageJSON = `{
	"Id": "sha256:a1b2c3d4e5f6abcdef012345678901234567890",
	"Config": {
		"User": "claude",
		"Env": ["PATH=/usr/bin", "TOOL_HOME=/home/claude"],
		"Labels": {
			"agentic.tool": "claude",
			"agentic.namespace": "agentic",
			"agentic.tool.definition": "test-hash",
			"agentic.tool.version": "1.2.3",
			"agentic.base": "node@24.0.0",
			"agentic.base.requested": "node",
			"agentic.version-args": "node@24",
			"agentic.version-pins": "node@22",
			"agentic.apt": "make,gcc",
			"agentic.aqua": "example/tool@v1.0.0",
			"agentic.built": "2026-05-01",
			"agentic.pulled": "2026-04-30",
			"agentic.version": "v1.0.0",
			"agentic.custom-installs": "helm,golangci-lint",
			"agentic.custom-installs.hash": "abc123",
			"agentic.cachebust": "test-cachebust",
			"agentic.proxy-trust": "true",
			"agentic.apt.refreshed": "2026-08-21T00:00:00Z",
			"agentic.install-checksum-skipped": "true",
			"agentic.inputs.hash": "test-inputs",
			"agentic.dockerd.parent": "sha256:0f0f0f0f0f0f"
		}
	}
}`

func TestInspectImage(t *testing.T) {
	client := newTestClient()

	t.Run("inspects the image and its size into every field", func(t *testing.T) {
		// Arrange
		callNum := 0
		var inspectArgs, lsArgs []string
		stubDockerRun(t, client, func(args ...string) (string, error) {
			callNum++
			switch callNum {
			case 1:
				inspectArgs = args
				return fullImageJSON, nil
			case 2:
				lsArgs = args
				return "1.23GB", nil
			}
			return "", nil
		})

		// Act
		info, err := client.InspectImage("agentic-claude")

		// Assert
		require.NoError(t, err)
		assert.Contains(t, inspectArgs, "agentic-claude")
		assert.Contains(t, lsArgs, "--filter=reference=agentic-claude")
		assert.Equal(t, &ImageInfo{
			Image:              "agentic-claude",
			Namespace:          "agentic",
			Tool:               "claude",
			DefinitionHash:     "test-hash",
			ID:                 "a1b2c3d4e5f6",
			FullID:             "sha256:a1b2c3d4e5f6abcdef012345678901234567890",
			User:               "claude",
			ContainerHome:      "/home/claude",
			Version:            "1.2.3",
			Base:               "node@24.0.0",
			RequestedBases:     "node",
			VersionArgs:        "node@24",
			VersionPins:        "node@22",
			Apt:                "make,gcc",
			Aqua:               "example/tool@v1.0.0",
			CustomInstalls:     "helm,golangci-lint",
			CustomInstallsHash: "abc123",
			Built:              "2026-05-01",
			Pulled:             "2026-04-30",
			CLIVersion:         "v1.0.0",
			CacheBust:          "test-cachebust",
			AptRefreshed:       "2026-08-21T00:00:00Z",
			ChecksumSkipped:    "true",
			InputsHash:         "test-inputs",
			ProxyTrust:         true,
			DockerdParent:      "sha256:0f0f0f0f0f0f",
			Size:               "1.23GB",
		}, info)
	})

	t.Run("falls back to the image name and its bases without those labels", func(t *testing.T) {
		// Arrange
		stubDockerRun(t, client, func(args ...string) (string, error) {
			if args[0] == "inspect" {
				return `{"Config": {"Labels": {"agentic.base": "node@24.0.0"}}}`, nil
			}
			return "1.23GB", nil
		})

		// Act
		info, err := client.InspectImage("agentic-claude")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, &ImageInfo{
			Image:          "agentic-claude",
			Namespace:      "agentic",
			Tool:           "claude",
			ContainerHome:  "/root",
			Base:           "node@24.0.0",
			RequestedBases: "node",
			Size:           "1.23GB",
		}, info)
	})

	t.Run("missing image returns nil", func(t *testing.T) {
		// Arrange
		stubDockerRunFixed(t, client, "", fmt.Errorf("error: no such object: agentic-missing"))

		// Act
		info, err := client.InspectImage("agentic-missing")

		// Assert
		require.NoError(t, err)
		assert.Nil(t, info)
	})

	t.Run("any other docker error is returned", func(t *testing.T) {
		// Arrange
		stubDockerRunFixed(t, client, "", fmt.Errorf("connection reset"))

		// Act
		info, err := client.InspectImage("agentic-claude")

		// Assert
		require.EqualError(t, err, "connection reset")
		assert.Nil(t, info)
	})

	t.Run("malformed JSON returns error", func(t *testing.T) {
		// Arrange
		stubDockerRunFixed(t, client, "not json", nil)

		// Act
		info, err := client.InspectImage("agentic-claude")

		// Assert
		require.Error(t, err)
		assert.Nil(t, info)
	})

}

func TestSaveImage(t *testing.T) {
	client := newTestClient()

	t.Run("streams docker save to the writer", func(t *testing.T) {
		// Arrange
		var gotArgs []string
		fakeOf(client).stream = func(w io.Writer, args ...string) error {
			gotArgs = args
			_, err := io.WriteString(w, "tar-bytes")
			return err
		}
		t.Cleanup(func() { fakeOf(client).stream = nil })
		var out strings.Builder

		// Act
		err := client.SaveImage("agentic-claude", &out)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"save", "agentic-claude"}, gotArgs)
		assert.Equal(t, "tar-bytes", out.String())
	})

	t.Run("wraps the error", func(t *testing.T) {
		// Arrange
		fakeOf(client).stream = func(io.Writer, ...string) error { return errors.New("boom") }
		t.Cleanup(func() { fakeOf(client).stream = nil })

		// Act
		err := client.SaveImage("agentic-claude", io.Discard)

		// Assert
		assert.ErrorContains(t, err, "save image agentic-claude: boom")
	})
}

func TestClient_ReadImageFile(t *testing.T) {
	client := newTestClient()

	for _, tc := range []struct {
		name    string
		out     string
		err     error
		want    []byte
		wantErr string
	}{
		{
			name: "reads the file in a hardened container",
			out:  "test-roots",
			want: []byte("test-roots"),
		},
		{
			name:    "refuses a file past the cap",
			out:     strings.Repeat("x", maxImageFileSize+1),
			wantErr: "read /etc/test.crt from agentic-claude: larger than 4194304 bytes",
		},
		{
			name:    "wraps the error",
			err:     errors.New("boom"),
			wantErr: "read /etc/test.crt from agentic-claude: boom",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			var gotArgs []string
			fakeOf(client).stream = func(w io.Writer, args ...string) error {
				gotArgs = args
				_, _ = io.WriteString(w, tc.out)
				return tc.err
			}
			t.Cleanup(func() { fakeOf(client).stream = nil })

			// Act
			got, err := client.ReadImageFile("agentic-claude", "/etc/test.crt")

			// Assert
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
			assert.Equal(t, readImageFileArgs("agentic-claude", "/etc/test.crt"), gotArgs)
		})
	}
}

func Test_readImageFileArgs(t *testing.T) {
	// Act
	args := readImageFileArgs("agentic-claude", "/etc/test.crt")

	// Assert
	want := hardenedRunArgs(platform.HostUser())
	want = append(want,
		"--pull=never",
		"--network=none",
		"--entrypoint=head",
		"agentic-claude",
		"-c",
		"4194305",
		"/etc/test.crt",
	)
	assert.Equal(t, want, args)
}

func Test_extractShortID(t *testing.T) {
	for _, tc := range []struct {
		name string
		id   string
		want string
	}{
		{name: "returns 12-char short ID", id: "sha256:a1b2c3d4e5f6abcdef012345678901234567890", want: "a1b2c3d4e5f6"},
		{name: "ID shorter than 19 chars returns empty", id: "sha256:short"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			id := extractShortID(tc.id)

			// Assert
			assert.Equal(t, tc.want, id)
		})
	}
}

func Test_resolveToolName(t *testing.T) {
	for _, tc := range []struct {
		name          string
		image         string
		toolLabel     string
		nsLabel       string
		wantNamespace string
		wantTool      string
	}{
		{
			name:          "labels take precedence over the parsed name",
			image:         "agentic-claude",
			toolLabel:     "copilot",
			nsLabel:       "myproject",
			wantNamespace: "myproject",
			wantTool:      "copilot",
		},
		{
			name:          "falls back to the parsed name without labels",
			image:         "myproject-claude",
			wantNamespace: "myproject",
			wantTool:      "claude",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			client := newTestClient()

			// Act
			namespace, tool := client.resolveToolName(tc.image, tc.toolLabel, tc.nsLabel)

			// Assert
			assert.Equal(t, tc.wantNamespace, namespace)
			assert.Equal(t, tc.wantTool, tool)
		})
	}
}

func Test_listAllRepositories(t *testing.T) {
	client := newTestClient()

	t.Run("lists the project's repositories with the extra filters, once each", func(t *testing.T) {
		// Arrange
		var capturedArgs []string
		stubDockerRun(t, client, func(args ...string) (string, error) {
			capturedArgs = args
			return "agentic-claude\n<none>\nagentic-claude\nmyproject-copilot\n", nil
		})

		// Act
		repos, err := client.listAllRepositories(ToolFilter("claude"))

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"agentic-claude", "myproject-copilot"}, repos)
		assert.Contains(t, capturedArgs, "--filter=label=project=agentic-cli")
		assert.Contains(t, capturedArgs, "--filter=label=agentic.tool=claude")
	})

	t.Run("docker error propagates", func(t *testing.T) {
		// Arrange
		stubDockerRunFixed(t, client, "", fmt.Errorf("docker daemon not running"))

		// Act
		_, err := client.listAllRepositories()

		// Assert
		require.Error(t, err)
	})

}

func TestListAllImages(t *testing.T) {
	// Arrange
	client := newTestClient()
	callNum := 0
	stubDockerRun(t, client, func(args ...string) (string, error) {
		callNum++
		switch callNum {
		case 1: // images --filter
			return "agentic-claude\nagentic-copilot\n", nil
		case 2: // inspect claude - image does not exist
			return "", fmt.Errorf("No such image: agentic-claude")
		case 3: // inspect copilot
			return `{"Id":"sha256:b2c3d4e5f6a7bcdef012345678901234567890","Config":{"Labels":{"agentic.tool":"copilot"}}}`, nil
		case 4: // image ls size copilot
			return "512MB", nil
		}
		return "", nil
	})

	// Act
	images, err := client.ListAllImages()

	// Assert
	require.NoError(t, err, "images where inspect returns nil are skipped")
	require.Len(t, images, 1)
	assert.Equal(t, "copilot", images[0].Tool)
}

func TestImageSize(t *testing.T) {
	client := newTestClient()

	t.Run("returns size", func(t *testing.T) {
		// Arrange
		stubDockerRunFixed(t, client, "1.23GB", nil)

		// Act
		size := client.imageSize("agentic-claude")

		// Assert
		assert.Equal(t, "1.23GB", size)
	})

	t.Run("error returns empty", func(t *testing.T) {
		// Arrange
		stubDockerRunFixed(t, client, "", fmt.Errorf("docker error"))

		// Act
		size := client.imageSize("agentic-claude")

		// Assert
		assert.Empty(t, size)
	})
}

func TestImageInfoBuiltBefore(t *testing.T) {
	cutoff := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)

	for _, tc := range []struct {
		name  string
		built string
		want  bool
	}{
		{name: "older build is before cutoff", built: "2026-09-20T10:00:00Z", want: true},
		{name: "newer build is not before cutoff", built: "2026-10-01T10:00:00Z"},
		{name: "missing label counts as before", want: true},
		{name: "invalid label counts as before", built: "not-a-time", want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := ImageInfo{Built: tc.built}.BuiltBefore(cutoff)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func TestImageInfo_HasLayer(t *testing.T) {
	for _, tc := range []struct {
		name string
		base string
		want bool
	}{
		{name: "listed layer", base: "node@24.1.0,java@21.0.1", want: true},
		{name: "unlisted layer", base: "node@24.1.0"},
		{name: "empty label"},
		{name: "name only as a prefix", base: "javafx@21"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := ImageInfo{Base: tc.base}.HasLayer("java")

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func TestImageRefreshReason(t *testing.T) {
	maxAge := 7 * 24 * time.Hour
	fresh := formatLabelTime(time.Now())
	stale := formatLabelTime(time.Now().Add(-maxAge - time.Hour))

	for _, tc := range []struct {
		name   string
		info   *ImageInfo
		maxAge time.Duration
		want   string
	}{
		{name: "missing image", maxAge: maxAge, want: "image missing"},
		{
			name:   "different CLI version",
			info:   &ImageInfo{CLIVersion: "v0.0.0", Built: fresh},
			maxAge: maxAge,
			want:   "built by a different agentic version",
		},
		{
			name:   "older than max age",
			info:   &ImageInfo{CLIVersion: buildinfo.Version, Built: stale},
			maxAge: maxAge,
			want:   "older than 7 days",
		},
		{name: "zero max age skips the age check", info: &ImageInfo{CLIVersion: buildinfo.Version, Built: stale}},
		{name: "current image", info: &ImageInfo{CLIVersion: buildinfo.Version, Built: fresh}, maxAge: maxAge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			reason := ImageRefreshReason(tc.info, tc.maxAge)

			// Assert
			assert.Equal(t, tc.want, reason)
		})
	}
}

func TestBuiltTools(t *testing.T) {
	// Arrange
	images := []*ImageInfo{{Tool: "claude"}, {Tool: "claude"}, {Tool: "copilot"}}

	// Act
	result := BuiltTools(images)

	// Assert
	assert.Equal(t, map[string]bool{"claude": true, "copilot": true}, result)
}

func TestImageInfo_IsToolImage(t *testing.T) {
	for _, tc := range []struct {
		name string
		info ImageInfo
		want bool
	}{
		{
			name: "a tool image",
			info: ImageInfo{Namespace: "agentic", Tool: "testtool"},
			want: true,
		},
		{name: "a sidecar has no namespace", info: ImageInfo{Tool: "proxy"}},
		{name: "a base image has no tool", info: ImageInfo{Namespace: "agentic"}},
		{
			name: "a dockerd image inherits the namespace",
			info: ImageInfo{Namespace: "agentic", Tool: "dockerd", DockerdParent: "sha256:test"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got := tc.info.IsToolImage()

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}
