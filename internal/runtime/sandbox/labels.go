package sandbox

// LabelEntry returns key=value, as runtimes set and filter labels.
func LabelEntry(key, value string) string {
	return key + "=" + value
}
