// Package versions holds the pinned versions and checksums images build with.
package versions

import (
	_ "embed" // for go:embed
	"encoding/json"
	"fmt"
	"maps"
)

// installChecksumsSuffix ends a tool's checksums.json key, e.g. claude_install.
const installChecksumsSuffix = "_install"

//go:embed versions.json
var versionsJSON []byte

//go:embed checksums.json
var checksumsJSON []byte

// Decoded once, so a corrupt embedded file panics at startup.
var (
	defaults      = mustDecode[Versions](versionsJSON, "versions.json")
	layerDefaults = mustDecode[map[string]string](versionsJSON, "versions.json")
	checksums     = mustDecode[Checksums](checksumsJSON, "checksums.json")
	allChecksums  = mustDecode[map[string]string](checksumsJSON, "checksums.json")
)

// Versions holds the pins read outside the layers (Go, Docker and Debian also pin the sidecars); a layer reads its own with Layer.
type Versions struct {
	Nvm              string `json:"nvm"`
	Aqua             string `json:"aqua"`
	AquaRegistry     string `json:"aqua_registry"`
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

// Defaults returns the versions from the embedded versions.json.
func Defaults() Versions {
	return defaults
}

// All returns every versions.json entry by key, for tests and tooling.
func All() map[string]string {
	return maps.Clone(layerDefaults)
}

// AllChecksums returns every checksums.json entry by key, for tests and tooling.
func AllChecksums() map[string]string {
	return maps.Clone(allChecksums)
}

// Layer returns runtime layer name's default version; "" if it has none.
func Layer(name string) string {
	return layerDefaults[name]
}

// DefaultChecksums returns the hashes from the embedded checksums.json.
func DefaultChecksums() Checksums {
	return checksums
}

// InstallChecksum returns tool's pinned install checksum; ok is false if none.
func InstallChecksum(tool string) (checksum string, ok bool) {
	checksum = allChecksums[tool+installChecksumsSuffix]
	return checksum, checksum != ""
}

// mustDecode decodes embedded JSON into a T, panicking on malformed data since that's a build mistake.
func mustDecode[T any](data []byte, name string) T {
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		panic(fmt.Sprintf("versions: parse embedded %s: %v", name, err))
	}
	return v
}
