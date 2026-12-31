//go:build integration

// Package dind checks the --dind Docker daemon, also through agentic-proxy.
package dind

import (
	"os"
	"testing"

	"github.com/dylanvgils/agentic-cli/test/integration/platform"
)

func TestMain(m *testing.M) {
	os.Exit(platform.DindMain(m))
}
