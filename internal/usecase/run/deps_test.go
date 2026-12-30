package run

import (
	"github.com/dylanvgils/agentic-cli/internal/infra/cmdlog"
	"github.com/dylanvgils/agentic-cli/internal/infra/secretstore"
	"github.com/dylanvgils/agentic-cli/internal/network/credentials"
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox"
)

var (
	_ Docker       = (*docker.Client)(nil)
	_ Microsandbox = (*microsandbox.Client)(nil)
	_ CommandLog   = (*cmdlog.Log)(nil)

	_ credentials.Store = (*secretstore.Store)(nil)

	_ microsandbox.ImageSource = dockerImages{}
)
