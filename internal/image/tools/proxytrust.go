package tools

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

// ProxyTrustEnvNames are the vars a decrypting run points at SystemCABundlePath, for clients that ignore it by
// default, e.g. NODE_EXTRA_CA_CERTS for Node and Bun and REQUESTS_CA_BUNDLE for Python requests.
var ProxyTrustEnvNames = []string{"SSL_CERT_FILE", "CURL_CA_BUNDLE", "GIT_SSL_CAINFO", "REQUESTS_CA_BUNDLE", "NODE_EXTRA_CA_CERTS"}

// javaTrustVars are the values javatrust.sh references.
type javaTrustVars struct {
	ProxyCAEnv         string
	MsbCA              string
	TrustStore         string
	TrustStorePassword string
}

// trustBlocks are the entrypoint blocks that trust the proxy CA: Java's trust store, only on the java extra.
func trustBlocks(img ImageInfo) []df.Block {
	if img.HasExtra(layerJava) {
		return []df.Block{javaTrustBlock()}
	}
	return nil
}

// javaTrustBlock is the entrypoint block that points Java, which ignores the PEM bundle, at a copy of the JDK's
// cacerts with the proxy and msb CAs added.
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
