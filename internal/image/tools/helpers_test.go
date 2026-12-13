package tools

// testRegistry returns a registry of tools with only names.
func testRegistry() *Registry {
	return NewRegistry(
		Tool{Name: "opencode"},
		Tool{Name: "claude"},
		Tool{Name: "copilot"},
	)
}
