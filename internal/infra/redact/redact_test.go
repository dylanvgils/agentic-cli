package redact

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestString_Format(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value String
		want  string
	}{
		{
			name:  "set value is redacted",
			value: "test-secret",
			want:  "[redacted]",
		},
		{
			name:  "empty value stays empty",
			value: "",
			want:  "",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%X", "%10s"} {
				// Act
				out := fmt.Sprintf(verb, tc.value)

				// Assert
				assert.Equal(t, tc.want, out, verb)
			}
		})
	}
}

func TestString_LogValue(t *testing.T) {
	for _, tc := range []struct {
		name       string
		newHandler func(*bytes.Buffer) slog.Handler
		want       string
	}{
		{
			name:       "text handler",
			newHandler: func(buf *bytes.Buffer) slog.Handler { return slog.NewTextHandler(buf, nil) },
			want:       "secret=[redacted] empty=\"\"",
		},
		{
			name:       "json handler",
			newHandler: func(buf *bytes.Buffer) slog.Handler { return slog.NewJSONHandler(buf, nil) },
			want:       `"secret":"[redacted]","empty":""`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			var buf bytes.Buffer
			logger := slog.New(tc.newHandler(&buf))

			// Act
			logger.Info("msg", slog.Any("secret", String("test-secret")), slog.Any("empty", String("")))

			// Assert
			assert.Contains(t, buf.String(), tc.want)
			assert.NotContains(t, buf.String(), "test-secret")
		})
	}
}

func TestString_Reveal(t *testing.T) {
	// Act
	result := String("test-secret").Reveal()

	// Assert
	assert.Equal(t, "test-secret", result)
}

func TestString_MarshalJSON(t *testing.T) {
	type holder struct {
		Secret String `json:"secret"`
	}

	for _, tc := range []struct {
		name  string
		value String
		want  string
	}{
		{
			name:  "set value is redacted",
			value: "test-secret",
			want:  `{"secret":"[redacted]"}`,
		},
		{
			name:  "empty value stays empty",
			value: "",
			want:  `{"secret":""}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			data, err := json.Marshal(holder{Secret: tc.value})

			// Assert
			require.NoError(t, err)
			assert.JSONEq(t, tc.want, string(data))
		})
	}
}
