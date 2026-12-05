// Package redact holds secret values so printing or logging them never shows the value.
package redact

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
)

// redacted replaces a non-empty secret wherever it is printed or logged.
const redacted = "[redacted]"

// String is a secret value that prints, logs and encodes as [redacted]; Reveal returns it.
type String string

// Format prints the value for every fmt verb as [redacted], or empty when empty.
func (s String) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, s.masked())
}

// LogValue logs the value as [redacted], or empty when empty.
func (s String) LogValue() slog.Value {
	return slog.StringValue(s.masked())
}

// MarshalJSON encodes the value as "[redacted]", or "" when empty; a file that needs it encodes Reveal instead.
func (s String) MarshalJSON() ([]byte, error) {
	return json.Marshal(s.masked())
}

// Reveal returns the real value, only where it is sent.
func (s String) Reveal() string {
	return string(s)
}

// masked hides a non-empty value and keeps an empty one visible as empty.
func (s String) masked() string {
	if s == "" {
		return ""
	}
	return redacted
}
