package aqua

import (
	"github.com/dylanvgils/agentic-cli/internal/infra/github"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
)

var (
	_ Docker      = (*docker.Client)(nil)
	_ TokenSource = (*github.Token)(nil)
)
