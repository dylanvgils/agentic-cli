package github

import "time"

const (
	// TokenEnv wins over TokenSecret.
	TokenEnv = "GITHUB_TOKEN"
	// TokenSecret is the stored token's name.
	TokenSecret = "github-public"

	// apiURL is the GitHub API.
	apiURL = "https://api.github.com"
	// requestTimeout bounds one API request.
	requestTimeout = 5 * time.Second
)
