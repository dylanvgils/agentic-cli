package credentials

const (
	// tenantHost is replaced by an entry's host.
	tenantHost = "{host}"
	// tenantHostRule describes the hosts a tenant preset takes; its arg is the domain.
	tenantHostRule = "must be <tenant>.%s: lowercase, without scheme, port, path or wildcard"
	// registryHostRule describes the hosts docker-registry takes.
	registryHostRule = "must be an exact hostname like harbor.example.com: lowercase, without scheme, port, path or wildcard"
	// storeScheme prefixes a secret kept in agentic's secret store.
	storeScheme = "store:"
	// authorizationHeader carries a bearer token.
	authorizationHeader = "Authorization"
)
