package upgradecheck

// Releases fetches and installs agentic releases; selfupdate.Releases does it from GitHub.
type Releases interface {
	LatestVersion() (string, error)
	Update(version string) error
}

// Prompter offers an agentic upgrade and reports whether to apply it.
type Prompter interface {
	OfferUpgrade(installed, latest string) bool
}
