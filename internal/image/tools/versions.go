package tools

import (
	_ "embed" // for go:embed
	"encoding/json"
	"fmt"
)

// installChecksumsSuffix ends the checksums.json key of each tool's install script, e.g. claude_install.
const installChecksumsSuffix = "_install"

//go:embed versions.json
var versionsJSON []byte

//go:embed checksums.json
var checksumsJSON []byte

var (
	// DefaultVersions holds the versions from the embedded versions.json.
	DefaultVersions = mustDecode[Versions](versionsJSON, "versions.json")

	// defaultChecksums holds the hashes from the embedded checksums.json.
	defaultChecksums = mustDecode[Checksums](checksumsJSON, "checksums.json")
)

// Versions holds the default version strings for each runtime layer plus pinned tags for utility base images.
type Versions struct {
	Node             string `json:"node"`
	Nvm              string `json:"nvm"`
	Aqua             string `json:"aqua"`
	AquaRegistry     string `json:"aqua_registry"`
	Java             string `json:"java"`
	Dotnet           string `json:"dotnet"`
	Go               string `json:"go"`
	Docker           string `json:"docker"`
	Busybox          string `json:"busybox"`
	Debian           string `json:"debian"`
	DistrolessDebian string `json:"distroless_debian"`
}

// Checksums holds integrity hashes for pinned artifacts that need verification.
type Checksums struct {
	Nvm       string `json:"nvm"`
	AquaAmd64 string `json:"aqua_amd64"`
	AquaArm64 string `json:"aqua_arm64"`
}

// ForLayer returns the default version string for the named runtime layer, or "" for unknown names.
func (v Versions) ForLayer(name string) string {
	switch name {
	case BaseLayer:
		return v.Debian
	case LayerNode:
		return v.Node
	case LayerJava:
		return v.Java
	case LayerDotnet:
		return v.Dotnet
	case LayerGo:
		return v.Go
	case LayerDocker:
		return v.Docker
	default:
		return ""
	}
}

// InstallChecksum returns the pinned checksum of tool's install script, from checksums.json's <tool>_install key.
func InstallChecksum(tool string) string {
	all := mustDecode[map[string]string](checksumsJSON, "checksums.json")
	return all[tool+installChecksumsSuffix]
}

// mustDecode decodes embedded JSON into a T, panicking on malformed data since that's a build mistake.
func mustDecode[T any](data []byte, name string) T {
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		panic(fmt.Sprintf("tools: parse embedded %s: %v", name, err))
	}
	return v
}
