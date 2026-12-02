package aqua

import (
	"errors"
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/image/tools"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestService_Search(t *testing.T) {
	list := "standard,cli/cli\nstandard,helm/helm\nstandard,helmfile/helmfile\nstandard,golangci/golangci-lint\n"

	t.Run("describes few matches, ignoring case, on the registry's base", func(t *testing.T) {
		// Arrange
		var described []string
		var opts tools.BuildOptions
		d := &fakeDocker{
			buildAquaImage: func(_ string, o tools.BuildOptions) error {
				opts = o
				return nil
			},
			aquaList: func(string, string) (string, error) { return list, nil },
			aquaDescribe: func(_, _ string, packages []string) (string, error) {
				described = packages
				return "- name: helm/helm@v3.19.0\n  description: Kubernetes package manager\n- name: helmfile/helmfile@v1.1.0\n", nil
			},
		}

		t.Setenv("GITHUB_TOKEN", "")
		secrets := fakeSecrets{values: map[string]string{"aqua": "test-secret"}}

		// Act
		result, err := New(d, secrets).Search("HELM", "registry.example.test")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, SearchResult{
			Packages: []tools.AquaPackage{
				{Name: "helm/helm", Version: "v3.19.0", Description: "Kubernetes package manager"},
				{Name: "helmfile/helmfile", Version: "v1.1.0"},
			},
			Detailed: true,
		}, result)
		assert.Equal(t, []string{"helm/helm", "helmfile/helmfile"}, described)
		assert.Equal(t, tools.BuildOptions{Registry: "registry.example.test"}, opts)
		assert.Equal(t, []string{"test-secret", "test-secret"}, d.tokens)
	})

	for _, tc := range []struct {
		name string
		list string
		term string
		want []tools.AquaPackage
	}{
		{name: "no match returns nothing", list: list, term: "terraform", want: []tools.AquaPackage{}},
		{name: "more matches than the detail limit return names only", list: manyPackages(detailLimit + 1), term: "example", want: namesOnly(tools.ParseAquaList(manyPackages(detailLimit + 1)))},
	} {
		t.Run(tc.name+" without describing", func(t *testing.T) {
			// Arrange
			described := false
			d := &fakeDocker{
				aquaList: func(string, string) (string, error) { return tc.list, nil },
				aquaDescribe: func(string, string, []string) (string, error) {
					described = true
					return "", nil
				},
			}

			// Act
			result, err := New(d, fakeSecrets{}).Search(tc.term, "")

			// Assert
			require.NoError(t, err)
			assert.Equal(t, SearchResult{Packages: tc.want}, result)
			assert.False(t, described)
		})
	}

	t.Run("aqua failure is returned", func(t *testing.T) {
		// Arrange
		d := &fakeDocker{aquaList: func(string, string) (string, error) { return "", errors.New("github unreachable") }}

		// Act
		_, err := New(d, fakeSecrets{}).Search("helm", "")

		// Assert
		require.EqualError(t, err, "github unreachable")
	})
}
