package github

import "time"

const (
	// TokenEnv is the host env var the token is read from first.
	TokenEnv = "GITHUB_TOKEN"
	// TokenSecret names the stored secret the token is read from without TokenEnv.
	TokenSecret = "github-public"

	// apiURL is the GitHub REST API's base URL.
	apiURL = "https://api.github.com"
	// requestTimeout bounds one API request.
	requestTimeout = 5 * time.Second
)
