package toolimage

import (
	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
)

// SystemCABundlePath is the Debian system trust bundle; a decrypting run mounts it with the proxy CA added.
const SystemCABundlePath = "/etc/ssl/certs/ca-certificates.crt"

const (
	// msbCAPath is where msb puts its TLS inspection CA in the guest.
	msbCAPath = "/.msb/tls/ca.pem"

	// javaTrustStorePath is the tmpfs copy of the JDK's cacerts the entrypoint adds the proxy and msb CAs to.
	javaTrustStorePath = "/tmp/agentic-java-cacerts"

	// javaTrustStorePassword is the JDK's default cacerts password; the store holds only public certs.
	javaTrustStorePassword = "changeit"
)

// javaTrustVars are the values javatrust.sh references.
type javaTrustVars struct {
	ProxyCAEnv         string
	MsbCA              string
	TrustStore         string
	TrustStorePassword string
}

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

// trustBlocks are the entrypoint blocks that trust the proxy CA: Java's trust store, only on the java extra.
func trustBlocks(img ImageInfo) []df.Block {
	if img.HasExtra(LayerJava) {
		return []df.Block{javaTrustBlock()}
	}
	return nil
}

// javaTrustBlock points Java at a copy of the JDK's cacerts with the proxy and msb CAs added.
func javaTrustBlock() df.Block {
	return scriptBlock("javatrust.sh", defaultJavaTrustVars())
}

// proxyTrustLabel marks the image as trusting the proxy CA; add it next to the entrypoint.
func proxyTrustLabel() df.Label {
	return df.Label{Key: ProxyTrustLabel, Value: "true"}
}

// defaultJavaTrustVars returns the javaTrustVars the images bake in.
func defaultJavaTrustVars() javaTrustVars {
	return javaTrustVars{
		ProxyCAEnv:         ProxyCAEnvName,
		MsbCA:              msbCAPath,
		TrustStore:         javaTrustStorePath,
		TrustStorePassword: javaTrustStorePassword,
	}
}
