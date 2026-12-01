package dind

// Shared constants of the package.

// Subdirectories of a per-run cert dir.
const (
	ServerCertSubdir = "server"
	ClientCertSubdir = "client"
)

// userName and Home match the upstream image's rootless user.
const (
	userName = "rootless"
	Home     = "/home/" + userName
)

const (
	// SeccompFileName is the per-run profile's name inside the run dir.
	SeccompFileName = "seccomp.json"
)
