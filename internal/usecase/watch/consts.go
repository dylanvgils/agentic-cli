package watch

// Shared constants of the package.

// The watchdog command's flags; home and docker-context are the root command's own.
const (
	FlagRun           = "run"
	FlagRuntime       = "runtime"
	FlagInstructions  = "instructions"
	FlagHome          = "home"
	FlagDockerContext = "docker-context"
	FlagPID           = "pid"
)

const (
	// readyLine is printed once the watchdog holds its handle.
	readyLine = "ready"
)
