package layers

import (
	"github.com/dylanvgils/agentic-cli/internal/image/versions"
)

// Builtin returns the Debian base and the extras, sorted by name, at their default versions.
func Builtin() *Set {
	defaults := versions.Defaults()
	checksums := versions.DefaultChecksums()
	debianVersion := versions.Layer(BaseName)
	dockerVersion := versions.Layer(DockerName)
	dotnetVersion := versions.Layer(DotnetName)
	goVersion := versions.Layer(GoName)
	javaVersion := versions.Layer(JavaName)
	nodeVersion := versions.Layer(NodeName)

	return newSet(
		baseLayer(debianVersion),
		dockerLayer(dockerVersion),
		dotnetLayer(dotnetVersion),
		goLayer(goVersion),
		javaLayer(javaVersion),
		nodeLayer(nodeVersion, defaults.Nvm, checksums.Nvm),
	)
}
