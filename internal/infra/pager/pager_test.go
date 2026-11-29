package pager

import (
	"bytes"
	"strings"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShow(t *testing.T) {
	// Arrange
	var buf bytes.Buffer
	text := strings.Repeat("line\n", 500)

	// Act
	err := Show(iostreams.New(strings.NewReader(""), &buf, &buf), text)

	// Assert - without a terminal it all goes out at once
	require.NoError(t, err)
	assert.Equal(t, text, buf.String())
}

func Test_pages(t *testing.T) {
	for _, tc := range []struct {
		name  string
		text  string
		rows  int
		width int
		want  []string
	}{
		{
			name:  "fits one screen",
			text:  "a\nb\n",
			rows:  5,
			width: 80,
			want:  []string{"a\nb\n"},
		},
		{
			name:  "splits at rows",
			text:  "a\nb\nc\n\ne\n",
			rows:  2,
			width: 80,
			want:  []string{"a\nb\n", "c\n\n", "e\n"},
		},
		{
			name:  "wrapped line takes the rows it wraps to",
			text:  "a\n" + strings.Repeat("x", 25) + "\nb\n",
			rows:  3,
			width: 10,
			want:  []string{"a\n", strings.Repeat("x", 25) + "\n", "b\n"},
		},
		{
			name:  "text without trailing newline keeps its end",
			text:  "a\nb",
			rows:  1,
			width: 80,
			want:  []string{"a\n", "b"},
		},
		{
			name: "empty text has no screens",
			rows: 5,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			screens := pages(tc.text, tc.rows, tc.width)

			// Assert
			assert.Equal(t, tc.want, screens)
		})
	}
}

func Test_rowsOf(t *testing.T) {
	for _, tc := range []struct {
		name string
		line string
		want int
	}{
		{name: "blank line takes a row", line: "\n", want: 1},
		{name: "fits the width", line: "0123456789\n", want: 1},
		{name: "wraps past the width", line: "0123456789a\n", want: 2},
		{name: "counts runes, not bytes", line: "ééééééééé\n", want: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			rows := rowsOf(tc.line, 10)

			// Assert
			assert.Equal(t, tc.want, rows)
		})
	}
}
