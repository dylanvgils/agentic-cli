package proxy

import "time"

// Shared constants of the package.

// Environment variables the host passes to the proxy container; internal wiring, not user config.
const (
	EnvRules       = "AGENTIC_PROXY_RULES"       // JSON allow rule list (see LoadRules)
	EnvLog         = "AGENTIC_PROXY_LOG"         // JSON-lines access-log path
	EnvAddr        = "AGENTIC_PROXY_ADDR"        // listen address, required
	EnvTZOffset    = "AGENTIC_PROXY_TZ_OFFSET"   // host UTC offset in seconds, for log times
	EnvMonitor     = "AGENTIC_PROXY_MONITOR"     // "true" to log without enforcing the allowlist
	EnvCADir       = "AGENTIC_PROXY_CA_DIR"      // dir holding CACertFile and CAKeyFile
	EnvCredentials = "AGENTIC_PROXY_CREDENTIALS" // JSON credential list path (see LoadCredentials)
	EnvClientNets  = "AGENTIC_PROXY_CLIENT_NETS" // comma-separated CIDRs allowed to use the proxy; it or EnvAuthToken required with credentials
	EnvAuthToken   = "AGENTIC_PROXY_AUTH_TOKEN"  // token clients must send as AuthUser's Proxy-Authorization password
)

// Files in the EnvCADir directory.
const (
	CACertFile = "ca.pem"
	CAKeyFile  = "ca-key.pem"
)

// Client auth and logging.
const (
	// AuthUser is the user name a client sends with the auth token, e.g. http://agentic:<token>@host:port.
	AuthUser = "agentic"

	// LogFileName is the access log's name in its run's log dir.
	LogFileName = "proxy.jsonl"

	// ReadyMessage is the message the proxy logs once it is listening.
	ReadyMessage = "listening"
)

// Timeouts.
const (
	// dialTimeout bounds how long the proxy waits to establish an upstream connection.
	dialTimeout = 30 * time.Second

	// handshakeTimeout bounds a TLS handshake, the tunnel's ClientHello read and a client request's headers.
	handshakeTimeout = 30 * time.Second

	// idleTimeout closes client connections left idle between requests.
	idleTimeout = 90 * time.Second

	// upstreamUserTimeout fails an upstream connection whose sent data stays unacknowledged, so a dead peer can't hang a tunnel.
	upstreamUserTimeout = 30 * time.Second

	// pingTimeout bounds an upstream HTTP/2 health-check ping.
	pingTimeout = 15 * time.Second
)

// Connection pools.
const (
	// maxIdleConnsPerHost keeps a burst's upstream connections warm for the next one; net/http keeps 2.
	maxIdleConnsPerHost = 32
)

// Fixed responses.
const (
	// proxyFailedText is the fixed body of a 500, so the tool never sees the proxy's internal error.
	proxyFailedText = "agentic proxy error"

	// connectEstablished answers a CONNECT the proxy takes over, before the tunnel's first byte.
	connectEstablished = "HTTP/1.1 200 Connection Established\r\n\r\n"
)

// Default destination ports.
const (
	portHTTP  = "80"
	portHTTPS = "443"
)
