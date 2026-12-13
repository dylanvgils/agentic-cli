package update

import (
	"github.com/dylanvgils/agentic-cli/internal/infra/version/fetch"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
)

var (
	_ Docker   = (*docker.Client)(nil)
	_ Upstream = fetch.Fetcher{}
)
