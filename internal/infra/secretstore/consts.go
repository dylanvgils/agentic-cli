package secretstore

const (
	// MaxValueSize caps a secret's size; real tokens are far smaller.
	MaxValueSize = 64 * 1024
	// servicePrefix starts each home's keychain service.
	servicePrefix = "agentic:"
	// idFile holds the store's keychain ID; the dot keeps it from clashing with a secret name.
	idFile = "keychain.id"
	// idBytes is the keychain ID's size in random bytes.
	idBytes = 8
	// storeDir is the store's dir in agentic home.
	storeDir = "secrets"
	// indexFile lists the stored secrets; secret names can't contain a dot, so it never clashes with one.
	indexFile = "index.json"
)
