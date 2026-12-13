// Package dockerfiletest compares generated Dockerfiles to expected files in tests.
package dockerfiletest

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/versions"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// sharedPlaceholder masks a value more than one pin key holds, since its key is ambiguous.
const sharedPlaceholder = "<pinned>"

var (
	// sourceLine is the Go source location comment dockerfile.Located adds.
	sourceLine = regexp.MustCompile(`(?m)^# (internal|cmd)/\S+:\d+\n`)

	// argDefault is an ARG with a default value.
	argDefault = regexp.MustCompile(`(?m)^(ARG \w+=)(.+)$`)

	// fromTag is the tag of a FROM image.
	fromTag = regexp.MustCompile(`(?m)^(FROM \S+):([^/\s:]+)(\s|$)`)

	// aquaRegistryRef is the aqua standard registry's pinned ref in aqua.yaml.
	aquaRegistryRef = regexp.MustCompile(`(?m)^(\s+ref: v)(\S+)$`)

	// distrolessDebian is the Debian release in the distroless image name.
	distrolessDebian = regexp.MustCompile(`(static-debian)(\d+)`)
)

// AssertGolden compares normalized got to path; update rewrites path first.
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

// normalize drops source comments and replaces values from the embedded pin files with named placeholders.
// Without this, every Renovate version bump and nightly checksum refresh would fail the expected-file tests.
// Only embedded pin values are masked, so overrides and non-pin defaults stay checked.
func normalize(content string) string {
	pins := pinPlaceholders()
	noSources := sourceLine.ReplaceAllString(content, "")
	noArgs := maskGroup(argDefault, noSources, func(groups []string) string {
		return groups[1] + maskValue(pins, groups[2])
	})
	noTags := maskGroup(fromTag, noArgs, func(groups []string) string {
		return groups[1] + ":" + maskTag(pins, groups[2]) + groups[3]
	})
	noRefs := maskGroup(aquaRegistryRef, noTags, func(groups []string) string {
		return groups[1] + maskValue(pins, groups[2])
	})
	return maskGroup(distrolessDebian, noRefs, func(groups []string) string {
		return groups[1] + maskValue(pins, groups[2])
	})
}

// pinPlaceholders maps each embedded pin value to <versions.KEY> or <checksums.KEY>.
func pinPlaceholders() map[string]string {
	pins := map[string]string{}
	add := func(file string, entries map[string]string) {
		for key, value := range entries {
			placeholder := "<" + file + "." + key + ">"
			if _, taken := pins[value]; taken {
				placeholder = sharedPlaceholder
			}
			pins[value] = placeholder
		}
	}
	add("versions", versions.All())
	add("checksums", versions.AllChecksums())
	return pins
}

// maskGroup replaces each match of re in content with replace's result for its submatches.
func maskGroup(re *regexp.Regexp, content string, replace func(groups []string) string) string {
	return re.ReplaceAllStringFunc(content, func(match string) string {
		groups := re.FindStringSubmatch(match)
		return replace(groups)
	})
}

// maskValue returns value's placeholder when it is a pin, else value.
func maskValue(pins map[string]string, value string) string {
	if placeholder, ok := pins[value]; ok {
		return placeholder
	}
	return value
}

// maskTag masks a pinned tag, or a pinned part before its first "-" (29-dind keeps -dind).
func maskTag(pins map[string]string, tag string) string {
	if placeholder, ok := pins[tag]; ok {
		return placeholder
	}
	prefix, suffix, found := strings.Cut(tag, "-")
	placeholder, ok := pins[prefix]
	if !found || !ok {
		return tag
	}
	return placeholder + "-" + suffix
}
