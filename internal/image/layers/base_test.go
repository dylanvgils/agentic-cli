package layers

import (
	"testing"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/image/versions"
	"github.com/stretchr/testify/assert"
)

func TestBaseStage(t *testing.T) {
	// Arrange
	pkgs := []string{"test-pkg"}

	// Act
	stage := BaseStage("test-version", "registry.example.test", pkgs)

	// Assert
	assert.Equal(t, df.From{Image: "registry.example.test/debian:${DEBIAN_VERSION}", As: BaseStageName}, stage.From)
	assert.Equal(t, []df.Arg{{Key: "DEBIAN_VERSION", Default: "test-version"}}, stage.GlobalArgs)
	assert.Contains(t, renderStage(stage), "test-pkg")
}

func Test_baseLayer(t *testing.T) {
	// Act
	base := baseLayer("test-version")

	// Assert
	assert.Equal(t, BaseName, base.Name)
	assert.Equal(t, "test-version", base.Version)
	assert.Equal(t, BasePackages(), base.AptPackages)
	assert.Nil(t, base.Stage)
}

func TestDebianImageFor(t *testing.T) {
	// Act
	result := DebianImageFor("")

	// Assert
	assert.Equal(t, "debian:"+versions.Defaults().Debian, result)
}

func TestBusyboxImageFor(t *testing.T) {
	// Act
	result := BusyboxImageFor("")

	// Assert
	assert.Equal(t, "busybox:"+versions.Defaults().Busybox, result)
}
