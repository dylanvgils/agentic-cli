package secretstore

const (
	// MaxValueSize caps a secret's size; real tokens are far smaller.
	MaxValueSize = 64 * 1024
	// service is the keychain service every secret is stored under.
	service = "agentic"
	// storeDir is the store's dir in agentic home.
	storeDir = "secrets"
	// indexFile lists the stored secrets; secret names can't contain a dot, so it never clashes with one.
	indexFile = "index.json"
)
