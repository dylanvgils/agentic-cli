package docker

import (
	"bytes"
	"cmp"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/infra/buildinfo"
	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// maxImageFileSize caps ReadImageFile, well above a system CA bundle (about 200 KiB).
const maxImageFileSize = 4 << 20

// ImageInfo holds metadata about a built tool image.
type ImageInfo struct {
	Image              string
	Namespace          string // image namespace (e.g. "agentic", "myproject")
	Tool               string // tool name (e.g. "claude", "copilot")
	DefinitionHash     string // agentic.tool.definition label
	ID                 string // 12-char short ID
	FullID             string // full image ID (e.g. "sha256:a1b2...")
	User               string // the image's USER
	ContainerHome      string // the image's TOOL_HOME env var, "/root" when unset
	Version            string // agentic.tool.version label
	Base               string // agentic.base label
	RequestedBases     string // agentic.base.requested label (comma-separated)
	VersionArgs        string // agentic.version-args label (layer name@version pairs used to build, e.g. "node@24,java@17")
	VersionPins        string // agentic.version-pins label (pinned versions, e.g. "java@17")
	Apt                string // agentic.apt label (comma-separated apt packages)
	Aqua               string // agentic.aqua label (comma-separated aqua packages)
	CustomInstalls     string // agentic.custom-installs label (comma-separated custom install names)
	CustomInstallsHash string // agentic.custom-installs.hash label (key of the stored custom installs)
	Built              string // agentic.built label
	Pulled             string // agentic.pulled label
	CLIVersion         string // agentic.version label (CLI version that built this image)
	CacheBust          string // agentic.cachebust label (CACHEBUST build-arg baked into the tool stage)
	AptRefreshed       string // agentic.apt.refreshed label (day the apt packages were installed)
	ProxyTrust         bool   // agentic.proxy-trust label (entrypoint trusts the proxy CA)
	DockerdParent      string // agentic.dockerd.parent label (full ID of the tool image a dockerd image derives from)
	Size               string // formatted size from docker image ls
}

// BuiltBefore reports whether the agentic.built label predates cutoff; a missing or invalid label counts as before.
func (i ImageInfo) BuiltBefore(cutoff time.Time) bool {
	built, ok := parseLabelTime(i.Built)
	return !ok || built.Before(cutoff)
}

// IsToolImage reports whether the image holds a tool; a dockerd image only inherits the labels.
func (i ImageInfo) IsToolImage() bool {
	return i.Namespace != "" && i.Tool != "" && i.DockerdParent == ""
}

// HasLayer reports whether the agentic.base label lists the extra layer name.
func (i ImageInfo) HasLayer(name string) bool {
	return slices.Contains(recoverExtras(i.Base), name)
}

// InspectImage returns metadata for the given Docker image, or nil, nil if it does not exist.
func (c *Client) InspectImage(name string) (*ImageInfo, error) {
	result, err := c.inspectImage(name)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, nil
	}

	labels := result.Config.Labels
	namespace, tool := c.resolveToolName(name, labels[labelTool], labels[labelNamespace])
	shortID := extractShortID(result.ID)
	home := containerHome(result.Config.Env)
	size := c.imageSize(name)

	return &ImageInfo{
		Image:              name,
		Namespace:          namespace,
		Tool:               tool,
		DefinitionHash:     labels[labelToolDefinition],
		ID:                 shortID,
		FullID:             result.ID,
		User:               result.Config.User,
		ContainerHome:      home,
		Version:            labels[labelToolVersion],
		Base:               labels[labelBase],
		RequestedBases:     requestedBases(labels),
		VersionArgs:        labels[labelVersionArgs],
		VersionPins:        labels[labelVersionPins],
		Apt:                labels[labelApt],
		Aqua:               labels[labelAqua],
		CustomInstalls:     labels[labelCustomInstalls],
		CustomInstallsHash: labels[labelCustomInstallsHash],
		Built:              labels[labelBuilt],
		Pulled:             labels[labelPulled],
		CLIVersion:         labels[labelCLIVersion],
		CacheBust:          labels[labelCacheBust],
		AptRefreshed:       labels[labelAptRefreshed],
		ProxyTrust:         labels[labelProxyTrust] == "true",
		DockerdParent:      labels[labelDockerdParent],
		Size:               size,
	}, nil
}

// ListAllImages returns metadata for every agentic-managed image; optional filters (e.g. ToolFilter) narrow the result set.
func (c *Client) ListAllImages(filters ...ImageFilter) ([]*ImageInfo, error) {
	repos, err := c.listAllRepositories(filters...)
	if err != nil {
		return nil, err
	}

	var images []*ImageInfo
	for _, repo := range repos {
		info, err := c.InspectImage(repo)
		if err != nil {
			return nil, err
		}
		if info == nil {
			continue
		}
		images = append(images, info)
	}

	return images, nil
}

// ImageID returns image's short ID; found is false when image is missing.
func (c *Client) ImageID(image string) (id string, found bool, err error) {
	result, err := c.inspectImage(image)
	if err != nil || result == nil {
		return "", false, err
	}
	return extractShortID(result.ID), true, nil
}

// SaveImage streams the image as a `docker save` tar archive to w.
func (c *Client) SaveImage(image string, w io.Writer) error {
	if err := c.stream(w, "save", image); err != nil {
		return fmt.Errorf("save image %s: %w", image, err)
	}
	return nil
}

// ReadImageFile returns the file at path in the local image, up to maxImageFileSize, read by a hardened container.
func (c *Client) ReadImageFile(image, path string) ([]byte, error) {
	var out bytes.Buffer
	args := readImageFileArgs(image, path)
	if err := c.stream(&out, args...); err != nil {
		return nil, fmt.Errorf("read %s from %s: %w", path, image, err)
	}
	if out.Len() > maxImageFileSize {
		return nil, fmt.Errorf("read %s from %s: larger than %d bytes", path, image, maxImageFileSize)
	}
	return out.Bytes(), nil
}

// ImageRefreshReason says why an agentic-built image (e.g. a sidecar) needs a rebuild, or "" if it is current; maxAge 0 skips the age check.
func ImageRefreshReason(info *ImageInfo, maxAge time.Duration) string {
	if info == nil {
		return "image missing"
	}

	if info.CLIVersion != buildinfo.Version {
		return "built by a different agentic version"
	}

	if maxAge > 0 && info.BuiltBefore(time.Now().Add(-maxAge)) {
		return fmt.Sprintf("older than %d days", int(maxAge.Hours()/24))
	}

	return ""
}

// BuiltTools returns the set of tool names that have at least one image in images.
func BuiltTools(images []*ImageInfo) map[string]bool {
	built := make(map[string]bool)
	for _, img := range images {
		built[img.Tool] = true
	}
	return built
}

// readImageFileArgs runs head on path in a network-less, local-only container, one byte past the cap to spot a larger file.
func readImageFileArgs(image, path string) []string {
	args := hardenedRunArgs(platform.HostUser())
	return append(args,
		pullNeverFlag,
		arg("network", "none"),
		arg("entrypoint", "head"),
		image,
		"-c",
		strconv.Itoa(maxImageFileSize+1),
		path,
	)
}

// resolveToolName determines the tool name and namespace for an image, preferring labels over parsing the image name.
func (c *Client) resolveToolName(image, toolLabel, namespaceLabel string) (namespace, tool string) {
	parsedNamespace, parsedTool := c.tools.ParseImageName(image)
	return cmp.Or(namespaceLabel, parsedNamespace), cmp.Or(toolLabel, parsedTool)
}

// extractShortID returns the 12-character short ID from a full Docker image ID (e.g. "sha256:a1b2c3d4e5f6...").
func extractShortID(id string) string {
	if len(id) < 19 {
		return ""
	}
	return id[7:19]
}

// imageSize returns the formatted size of a Docker image, or empty string if unavailable.
func (c *Client) imageSize(name string) string {
	out, err := c.run("image", "ls", arg("format", "{{.Size}}"), referenceFilter(name))
	size := strings.TrimSpace(out)
	if err != nil || size == "" {
		return ""
	}
	return size
}

// listAllRepositories returns the repository names of every agentic-managed image, narrowed by any filters.
func (c *Client) listAllRepositories(filters ...ImageFilter) ([]string, error) {
	args := []string{
		"images",
		arg("format", "{{.Repository}}"),
		labelFilter(sandbox.LabelProject, sandbox.LabelProjectVal),
	}
	for _, f := range filters {
		args = append(args, string(f))
	}

	out, err := c.run(args...)
	if err != nil {
		return nil, err
	}

	seen := make(map[string]bool)
	var repos []string
	for repo := range strings.FieldsSeq(out) {
		if repo == "<none>" || seen[repo] {
			continue
		}
		seen[repo] = true
		repos = append(repos, repo)
	}

	return repos, nil
}
