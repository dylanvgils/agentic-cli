package layers

import (
	"testing"

	df "github.com/dylanvgils/agentic-cli/internal/image/dockerfile"
	"github.com/stretchr/testify/assert"
)

func TestSet_Get(t *testing.T) {
	set := testSet()

	for _, tc := range []struct {
		name   string
		layer  string
		wantOK bool
	}{
		{name: "finds the base", layer: BaseName, wantOK: true},
		{name: "finds an extra", layer: "test-b", wantOK: true},
		{name: "misses an unknown name", layer: "test-unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			layer, ok := set.Get(tc.layer)

			// Assert
			assert.Equal(t, tc.wantOK, ok)
			if tc.wantOK {
				assert.Equal(t, tc.layer, layer.Name)
			}
		})
	}
}

func TestSet_All(t *testing.T) {
	// Arrange
	set := testSet()

	// Act
	all := set.All()
	all[0].Name = "test-changed"

	// Assert - a copy callers can't edit the set through
	assert.Equal(t, []string{BaseName, "test-a", "test-b"}, set.Names())
}

func TestSet_Extras(t *testing.T) {
	// Arrange
	set := testSet()

	// Act
	extras := set.Extras()

	// Assert
	assert.Equal(t, []string{"test-a", "test-b"}, extras)
}

func TestSet_Packages(t *testing.T) {
	// Arrange
	set := testSet()

	// Act
	pkgs := set.Packages([]string{"test-b", "test-unknown"})

	// Assert
	assert.Equal(t, []string{"test-base-pkg", "test-b-pkg"}, pkgs)
}

func TestSet_SortExtras(t *testing.T) {
	set := testSet()

	t.Run("sorts into the set's order and deduplicates", func(t *testing.T) {
		// Act
		result := set.SortExtras([]string{"test-b", "test-a", "test-b"})

		// Assert
		assert.Equal(t, []string{"test-a", "test-b"}, result)
	})

	t.Run("does not mutate input", func(t *testing.T) {
		// Arrange
		input := []string{"test-b", "test-a"}

		// Act
		_ = set.SortExtras(input)

		// Assert
		assert.Equal(t, []string{"test-b", "test-a"}, input)
	})
}

func TestBuildLayers(t *testing.T) {
	// Act
	result := BuildLayers([]string{"dotnet", "java"})

	// Assert
	assert.Equal(t, []string{BaseName, "dotnet", "java"}, result)
}

// testSet returns a set of a test base and the extras test-a and test-b.
func testSet() *Set {
	base := Layer{
		Name:        BaseName,
		AptPackages: []string{"test-base-pkg"},
	}
	stage := func(prevStage, _ string) df.Stage {
		return df.NewStage(df.From{Image: prevStage}).Build()
	}
	return newSet(
		base,
		Layer{Name: "test-a", Stage: stage},
		Layer{
			Name:        "test-b",
			AptPackages: []string{"test-b-pkg"},
			Stage:       stage,
		},
	)
}
