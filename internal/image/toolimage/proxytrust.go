package toolimage

import (
	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
)

// SystemCABundlePath is the Debian system trust bundle; a decrypting run mounts it with the proxy CA added.
const SystemCABundlePath = "/etc/ssl/certs/ca-certificates.crt"

// ProxyTrustEnvNames point clients that ignore the system bundle, such as Node and Python requests, at it.
func ProxyTrustEnvNames() []string {
	return []string{
		"SSL_CERT_FILE",
		"CURL_CA_BUNDLE",
		"GIT_SSL_CAINFO",
		"REQUESTS_CA_BUNDLE",
		"NODE_EXTRA_CA_CERTS",
	}
}

// proxyTrustLabel marks the image as trusting the proxy CA; add it next to the entrypoint.
func proxyTrustLabel() df.Label {
	return df.Label{Key: ProxyTrustLabel, Value: "true"}
}
