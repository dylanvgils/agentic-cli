package layers

import (
	_ "embed" // for javaTrustScript

	"github.com/dylanvgils/agentic-cli/internal/image/buildsteps"
	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

const (
	// msbCAPath is where msb puts its TLS inspection CA in the guest.
	msbCAPath = "/.msb/tls/ca.pem"

	// javaTrustStorePath is the tmpfs copy of the JDK's cacerts the entrypoint adds the proxy and msb CAs to.
	javaTrustStorePath = "/tmp/agentic-java-cacerts"

	// javaTrustStorePassword is the JDK's default cacerts password; the store holds only public certs.
	javaTrustStorePassword = "changeit"
)

// javaTrustScript adds the proxy and msb CAs to Java's trust store in the entrypoint.
//
//go:embed javatrust.sh
var javaTrustScript string

// javaTrustVars are the values javatrust.sh references.
type javaTrustVars struct {
	ProxyCAEnv         string
	MsbCA              string
	TrustStore         string
	TrustStorePassword string
}

// javaTrustBlock points Java at a copy of the JDK's cacerts with the proxy and msb CAs added.
func javaTrustBlock() df.Block {
	vars := defaultJavaTrustVars()
	return buildsteps.ScriptBlock("javatrust.sh", javaTrustScript, vars)
}

// defaultJavaTrustVars returns the javaTrustVars the images bake in.
func defaultJavaTrustVars() javaTrustVars {
	return javaTrustVars{
		ProxyCAEnv:         sandbox.ProxyCAEnvName,
		MsbCA:              msbCAPath,
		TrustStore:         javaTrustStorePath,
		TrustStorePassword: javaTrustStorePassword,
	}
}
