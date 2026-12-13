package buildsteps

const (
	// AptUpdate refreshes the apt lists before an install.
	AptUpdate = "apt-get update -yq"

	// AptCleanup removes the apt lists after an install.
	AptCleanup = "rm -rf /var/lib/apt/lists/*"
)
