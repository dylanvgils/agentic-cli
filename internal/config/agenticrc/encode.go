package agenticrc

import (
	"fmt"
	"strings"

	"github.com/BurntSushi/toml"
)

// maxLineLen is the length past which an array gets one item per line.
const maxLineLen = 80

// Encode returns c as a standalone .agenticrc.toml: root is set so parent layers don't merge in again. Tools are left
// out, as they live in tool files.
func (c *Config) Encode() (string, error) {
	standalone := *c
	standalone.Root = true
	standalone.Tools = nil

	var b strings.Builder
	enc := toml.NewEncoder(&b)
	enc.Indent = ""
	if err := enc.Encode(standalone); err != nil {
		return "", err
	}

	return tidy(b.String())
}

// tidy rewrites an encoded doc: one blank line before each table, long arrays one item per line, multi-line strings as such.
func tidy(doc string) (string, error) {
	var b strings.Builder
	for line := range strings.Lines(doc) {
		line = strings.TrimSuffix(line, "\n")
		switch {
		case line == "":
			continue
		case strings.HasPrefix(line, "["):
			if b.Len() > 0 {
				b.WriteString("\n")
			}
		default:
			var err error
			if line, err = tidyValue(line); err != nil {
				return "", err
			}
		}

		b.WriteString(line + "\n")
	}

	return b.String(), nil
}

// tidyValue returns a "key = value" line with its value spread over lines where that reads better.
func tidyValue(line string) (string, error) {
	key, raw, _ := strings.Cut(line, " = ")
	var doc map[string]any
	if _, err := toml.Decode("v = "+raw, &doc); err != nil {
		return "", fmt.Errorf("re-reading %s: %w", key, err)
	}

	switch v := doc["v"].(type) {
	case string:
		if text, ok := multilineString(v); ok {
			return key + " = " + text, nil
		}
	case []any:
		if len(line) > maxLineLen {
			array, err := multilineArray(v)
			return key + " = " + array, err
		}
	}

	return line, nil
}

// multilineString returns s as a multi-line literal string, if it spans lines and fits one.
func multilineString(s string) (string, bool) {
	if !strings.Contains(s, "\n") || strings.Contains(s, "'''") || strings.ContainsFunc(s, isControl) {
		return "", false
	}
	return "'''\n" + s + "'''", true
}

// multilineArray returns items as a TOML array with one item per line.
func multilineArray(items []any) (string, error) {
	var b strings.Builder
	b.WriteString("[\n")
	for _, item := range items {
		value, err := encodeValue(item)
		if err != nil {
			return "", err
		}
		b.WriteString("  " + value + ",\n")
	}
	b.WriteString("]")
	return b.String(), nil
}

// encodeValue returns v as a TOML value.
func encodeValue(v any) (string, error) {
	out, err := toml.Marshal(map[string]any{"v": v})
	if err != nil {
		return "", err
	}

	value := strings.TrimPrefix(string(out), "v = ")
	return strings.TrimSuffix(value, "\n"), nil
}

// isControl reports whether r can't appear as-is in a literal string.
func isControl(r rune) bool {
	return (r < 0x20 && r != '\n' && r != '\t') || r == 0x7f
}
