package toolimage

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
)

// InputsHash hashes t's Dockerfile without custom installs, and the host user.
func InputsHash(t tools.Tool, set *layers.Set, opts BuildOptions) string {
	hashed := opts
	// An image whose custom installs can't be found keeps its hash
	hashed.CustomInstalls = nil

	content, err := GenerateDockerfile(t, set, hashed)
	if err != nil {
		// The build itself reports it
		return ""
	}

	host := platform.HostUser()
	inputs := fmt.Sprintf("%d:%d\n%s", host.UID, host.GID, content)
	sum := sha256.Sum256([]byte(inputs))
	return hex.EncodeToString(sum[:])
}
