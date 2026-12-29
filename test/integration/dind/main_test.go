//go:build integration

// Package dind checks pulls and builds with a --dind Docker daemon through agentic-proxy.
package dind

import (
	"os"
	"testing"

	"github.com/dylanvgils/agentic-cli/test/integration/platform"
)

func TestMain(m *testing.M) {
	os.Exit(platform.DindMain(m))
}
