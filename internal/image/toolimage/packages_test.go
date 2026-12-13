package toolimage

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/layers"
	"github.com/stretchr/testify/assert"
)

func TestMergePackages(t *testing.T) {
	for _, tc := range []struct {
		name       string
		base       []string
		additional []string
		want       []string
	}{
		{
			name:       "appends additional to base",
			base:       []string{"make"},
			additional: []string{"gcc"},
			want:       []string{"make", "gcc"},
		},
		{
			name:       "deduplicates in declaration order",
			base:       []string{"make", "gcc"},
			additional: []string{"gcc", "jq"},
			want:       []string{"make", "gcc", "jq"},
		},
		{
			name: "nil additional returns base",
			base: []string{"make"},
			want: []string{"make"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			result := MergePackages(tc.base, tc.additional)

			// Assert
			assert.Equal(t, tc.want, result)
		})
	}
}

func TestMergePackages_keepsBase(t *testing.T) {
	// Arrange
	base := make([]string, 1, 2)
	base[0] = "make"

	// Act
	MergePackages(base, []string{"gcc"})

	// Assert - base's spare capacity is never written
	assert.Equal(t, []string{"make", ""}, base[:2])
}

func Test_collectPackages(t *testing.T) {
	// Arrange
	set := layers.Builtin()
	extras := []string{layers.NodeName}
	layerPkgs := set.Packages(extras)

	// Act
	result := collectPackages(set, extras, []string{"make", layerPkgs[0]})

	// Assert - user packages follow the layers' packages, without duplicates
	assert.Equal(t, append(layerPkgs, "make"), result)
}
