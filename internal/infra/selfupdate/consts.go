package selfupdate

import "time"

// Shared constants of the package.

const (
	// binaryName is the CLI binary in each release archive.
	binaryName = "agentic"

	// cosignTimeout bounds one signature check.
	cosignTimeout = time.Minute
)
