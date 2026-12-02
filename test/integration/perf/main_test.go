//go:build integration

// Package perf measures request latency through agentic-proxy against direct requests, on every runtime and proxy
// backend. It reports numbers and never asserts them; it runs only with AGENTIC_ITEST_PERF=1 (make bench-proxy-e2e).
package perf

import (
	"fmt"
	"os"
	"testing"

	"github.com/dylanvgils/agentic-cli/test/integration/platform"
)

// perfEnv turns the package on; without it, make test-integration and CI skip it before building anything.
const perfEnv = "AGENTIC_ITEST_PERF"

func TestMain(m *testing.M) {
	if os.Getenv(perfEnv) != "1" {
		fmt.Println("perf: set " + perfEnv + "=1 to run (make bench-proxy-e2e)")
		os.Exit(0)
	}
	os.Exit(platform.RuntimesMain(m))
}
