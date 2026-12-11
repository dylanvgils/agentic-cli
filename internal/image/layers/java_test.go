package layers

import (
	"strings"
	"testing"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_javaLayer(t *testing.T) {
	layer := javaLayer("test-version")

	t.Run("ships the maven proxy settings after creating their dir", func(t *testing.T) {
		// Act
		stage := layer.Stage("base", "test-version")

		// Assert
		rendered := df.File{Stages: []df.Stage{stage}}.Render()
		mkdir := strings.Index(rendered, "mkdir -p /etc/agentic/maven")
		require.NotEqual(t, -1, mkdir)
		settings := strings.Index(rendered, "COPY --chmod=0644 <<'EOF' /etc/agentic/maven/settings.xml")
		require.NotEqual(t, -1, settings)
		assert.Less(t, mkdir, settings)
	})

	t.Run("trusts the proxy CA, then points Maven at the proxy, in the entrypoint", func(t *testing.T) {
		// Act
		blocks := layer.Entrypoint

		// Assert
		assert.Equal(t, []df.Block{javaTrustBlock(), mavenSettingsBlock()}, blocks)
	})
}
