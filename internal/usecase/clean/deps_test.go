package clean

import (
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox"
	"github.com/dylanvgils/agentic-cli/internal/usecase/toolruns"
)

var (
	_ Docker       = (*docker.Client)(nil)
	_ ImageCleaner = (*microsandbox.Client)(nil)
	_ ActiveRuns   = (*toolruns.Service)(nil)
)
