package tools

import (
	"path"

	"github.com/dylanvgils/agentic-cli/internal/image/marketplace"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// MarketplacesScriptVars are a MarketplacesScript's template values.
type MarketplacesScriptVars struct {
	// Dir is the marketplaces dir under the container home.
	Dir string
}

// MarketplacesVars returns the values images bake in.
func MarketplacesVars() MarketplacesScriptVars {
	return MarketplacesScriptVars{Dir: marketplace.MarketplacesDirName}
}

// StateMount mounts sub (empty: all) of tool's state dir at containerPath.
func StateMount(tool, sub, containerPath string) string {
	hostPath := path.Join(toolHomeVar, ToolsDirName, tool, sub)
	return sandbox.VolumeMount(hostPath, containerPath)
}

// MarketplaceMount mounts a synced marketplace clone read-only under $CONTAINER_HOME/marketplaces.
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
