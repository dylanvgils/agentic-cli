//go:build integration

package images

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/dylanvgils/agentic-cli/test/integration/platform"
	"github.com/stretchr/testify/assert"
)

// npmInstallScript packs a package and installs it from the tarball, so it needs no registry.
const npmInstallScript = `set -e
mkdir -p /tmp/dep /tmp/app
cd /tmp/dep
echo '{"name":"example-dep","version":"1.0.0"}' > package.json
npm pack --pack-destination /tmp/app
cd /tmp/app
echo '{"name":"example-app","version":"1.0.0"}' > package.json
npm install --no-audit ./example-dep-1.0.0.tgz
echo "installed=$(ls node_modules)"`

// TestLayerSmoke checks every extra base layer's runtime starts in the hardened container, through the version script
// the layer installs.
func TestLayerSmoke(t *testing.T) {
	t.Parallel()

	set := layers.Builtin()
	for _, name := range set.Extras() {
		t.Run(name+" prints its version", func(t *testing.T) {
			t.Parallel()

			// Act
			out := platform.NewToolRun(t).
				InNamespace(platform.LayersNamespace).
				WithDefaultMemory().
				Run("agentic-version-" + name)

			// Assert
			assert.Regexp(t, `\d+\.\d+\.\d+`, out)
		})
	}
}

// TestMavenProxySettings checks the java image's entrypoint renders the Maven proxy settings and points Maven at them.
func TestMavenProxySettings(t *testing.T) {
	t.Parallel()

	// Act
	out := platform.NewToolRun(t).
		InNamespace(platform.LayersNamespace).
		WithProxy().
		WithIntegrationFlag("maven").
		ViaEntrypoint().
		Run(`echo "maven=$MAVEN_ARGS"; grep -c '<port>3128</port>' "${MAVEN_ARGS#--global-settings }"`)

	// Assert
	assert.Contains(t, out, "maven=--global-settings /tmp/agentic-maven-settings.xml\n2\n")
}

// TestNpmInstall checks npm can install in the node image, whose home is read-only but for npm's cache.
func TestNpmInstall(t *testing.T) {
	t.Parallel()

	// Act
	out := platform.NewToolRun(t).
		InNamespace(platform.LayersNamespace).
		WithDefaultMemory().
		Run(npmInstallScript)

	// Assert
	assert.Contains(t, out, "installed=example-dep")
}
