package secretstore

const (
	// MaxValueSize caps a secret's size; real tokens are far smaller.
	MaxValueSize = 64 * 1024
	// servicePrefix starts each agentic home's keychain service.
	servicePrefix = "agentic:"
	// serviceHashLen is how many hex digits of the home path's hash end the keychain service.
	serviceHashLen = 12
	// storeDir is the store's dir in agentic home.
	storeDir = "secrets"
	// indexFile lists the stored secrets; secret names can't contain a dot, so it never clashes with one.
	indexFile = "index.json"
)
