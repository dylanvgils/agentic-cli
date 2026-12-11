package tool

import (
	"path"

	"github.com/dylanvgils/agentic-cli/internal/image/marketplace"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// StateMount mounts tool's state entry sub under $TOOL_HOME/tools/<tool> at containerPath; an empty sub mounts the
// whole tool dir.
func StateMount(tool, sub, containerPath string) string {
	hostPath := path.Join(toolHomeVar, ToolsDirName, tool, sub)
	return sandbox.VolumeMount(hostPath, containerPath)
}

// MarketplaceMount mounts a synced marketplace clone read-only under $CONTAINER_HOME/marketplaces, outside any tool's own state tree.
func MarketplaceMount(name, url string) string {
	cloneDir := marketplace.CloneDirName(url)
	hostPath := path.Join(toolHomeVar, marketplace.MarketplacesDirName, cloneDir)
	containerPath := path.Join("$CONTAINER_HOME", marketplace.MarketplacesDirName, name)
	return sandbox.VolumeMount(hostPath, containerPath, sandbox.VolumeOptions{ReadOnly: true})
}

// TmpDir is the /tmp every tool writes to.
func TmpDir() sandbox.EphemeralDir {
	return sandbox.EphemeralDir{Path: "/tmp", Size: "1g"}
}
