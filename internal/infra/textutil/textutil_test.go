package textutil

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTruncate(t *testing.T) {
	for _, tc := range []struct {
		name string
		s    string
		want string
	}{
		{name: "short string is unchanged", s: "node", want: "node"},
		{name: "string at the limit is unchanged", s: "node@24", want: "node@24"},
		{name: "long string is cut and marked", s: "node@24,java@21", want: "node@24..."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := Truncate(tc.s, 7)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}
