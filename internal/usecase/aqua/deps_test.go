package aqua

import (
	"github.com/dylanvgils/agentic-cli/internal/infra/secretstore"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
)

var (
	_ Docker  = (*docker.Client)(nil)
	_ Secrets = (*secretstore.Store)(nil)
)
