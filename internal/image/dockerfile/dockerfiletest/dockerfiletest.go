// Package dockerfiletest compares generated Dockerfiles to expected files in tests.
package dockerfiletest

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	// sourceLine is the Go source location comment dockerfile.Located adds.
	sourceLine = regexp.MustCompile(`(?m)^# (internal|cmd)/\S+:\d+\n`)

	// pinnedArg is an ARG with a version or checksum default.
	pinnedArg = regexp.MustCompile(`(?m)^ARG (\w*_VERSION|\w*CHECKSUM\w*)=.*$`)

	// fromTag is the tag of a FROM image.
	fromTag = regexp.MustCompile(`(?m)^(FROM \S+):[^/\s:]+(\s|$)`)

	// aquaRegistryRef is the aqua standard registry's pinned ref in aqua.yaml.
	aquaRegistryRef = regexp.MustCompile(`(?m)^(\s+ref: v)\S+$`)

	// distrolessDebian is the Debian release in the distroless image name.
	distrolessDebian = regexp.MustCompile(`static-debian\d+`)
)

// AssertGolden compares the normalized got to the file at path, or rewrites the file first when update is set.
func AssertGolden(t *testing.T, path, got string, update bool) {
	t.Helper()
	normalized := normalize(got)
	if update {
		dir := filepath.Dir(path)
		require.NoError(t, os.MkdirAll(dir, 0o750))                       //nolint:forbidigo // test-only expected files
		require.NoError(t, os.WriteFile(path, []byte(normalized), 0o600)) //nolint:forbidigo // test-only expected files
	}

	want, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(want), normalized)
}

// normalize drops source comments and replaces pinned versions, checksums and image tags with placeholders.
// Without this, every Renovate version bump and nightly checksum refresh would fail the expected-file tests;
// the exact pins are covered by the versions and layer unit tests.
func normalize(content string) string {
	noSources := sourceLine.ReplaceAllString(content, "")
	noArgs := pinnedArg.ReplaceAllString(noSources, "ARG $1=<pinned>")
	noTags := fromTag.ReplaceAllString(noArgs, "$1:<tag>$2")
	noRefs := aquaRegistryRef.ReplaceAllString(noTags, "${1}<pinned>")
	return distrolessDebian.ReplaceAllString(noRefs, "static-debian<pinned>")
}
