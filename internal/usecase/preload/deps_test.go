package preload

import (
	"github.com/dylanvgils/agentic-cli/internal/runtime/docker"
	"github.com/dylanvgils/agentic-cli/internal/runtime/microsandbox"
)

var (
	_ Microsandbox             = (*microsandbox.Client)(nil)
	_ microsandbox.ImageSource = (*docker.Client)(nil)
)
