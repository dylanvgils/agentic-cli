//go:build integration

package dind

import (
	"testing"
	"time"

	"github.com/dylanvgils/agentic-cli/test/integration/platform"
	"github.com/stretchr/testify/assert"
)

// TestDindReapsProcesses checks finished containers leave no zombies in the sidecar.
func TestDindReapsProcesses(t *testing.T) {
	// Arrange
	tool := platform.NewToolRun(t).WithDind()

	tool.During(func() {
		toolContainer := tool.Containers()[0]
		sidecar := sidecarOf(t, tool)

		// Act
		platform.Docker(t, "exec", toolContainer, "sh", "-c", containersScript(5))

		// Assert
		assert.Eventually(t, func() bool {
			return len(zombies(t, sidecar)) == 0
		}, 10*time.Second, 500*time.Millisecond, "exited processes are left in the sidecar")
	})
}
