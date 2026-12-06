package iostreams

import (
	"bytes"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestStyle covers each color method with color on and off.
func TestStyle(t *testing.T) {
	for _, tc := range []struct {
		name  string
		color bool
		apply func(Style) string
		want  string
	}{
		{
			name:  "dim",
			color: true,
			apply: func(st Style) string { return st.Dim("what it does") },
			want:  "\x1b[2mwhat it does\x1b[0m",
		},
		{
			name:  "green",
			color: true,
			apply: func(st Style) string { return st.Green("+ host") },
			want:  "\x1b[32m+ host\x1b[0m",
		},
		{name: "red", color: true, apply: func(st Style) string { return st.Red("- host") }, want: "\x1b[31m- host\x1b[0m"},
		{name: "dim without color", apply: func(st Style) string { return st.Dim("what it does") }, want: "what it does"},
		{name: "green without color", apply: func(st Style) string { return st.Green("+ host") }, want: "+ host"},
		{name: "red without color", apply: func(st Style) string { return st.Red("- host") }, want: "- host"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			st := NewStyle(tc.color)

			// Act
			got := tc.apply(st)

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}

func Test_useColor(t *testing.T) {
	t.Run("non-file writer", func(t *testing.T) {
		// Arrange
		var buf bytes.Buffer

		// Act
		got := useColor(&buf)

		// Assert
		assert.False(t, got)
	})

	t.Run("non-terminal file", func(t *testing.T) {
		// Arrange
		f, err := os.CreateTemp(t.TempDir(), "log")
		require.NoError(t, err)
		defer f.Close() //nolint:errcheck

		// Act
		got := useColor(f)

		// Assert
		assert.False(t, got)
	})

	t.Run("NO_COLOR set", func(t *testing.T) {
		// Arrange
		t.Setenv("NO_COLOR", "1")

		// Act
		got := useColor(os.Stderr)

		// Assert
		assert.False(t, got)
	})
}
