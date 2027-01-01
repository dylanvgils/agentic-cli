package precedence

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	acmeURL = "https://git.example.test/acme.git"
	teamURL = "https://git.example.test/team.git"
)

func TestMarketplaces(t *testing.T) {
	// Arrange
	acme := agenticrc.Marketplace{
		Name: "acme",
		URL:  acmeURL,
	}
	team := agenticrc.Marketplace{
		Name: "team",
		URL:  teamURL,
	}
	copilotOnly := agenticrc.Marketplace{
		Name:  "copilot-only",
		URL:   teamURL,
		Tools: []string{"copilot"},
	}
	rc := &agenticrc.Config{Marketplaces: []agenticrc.Marketplace{copilotOnly, team}}

	// Act
	merged, err := Marketplaces([]agenticrc.Marketplace{acme}, rc, "claude")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []Marketplace{
		{
			Marketplace: acme,
			MachineWide: true,
		},
		{
			Marketplace: team,
			ProjectName: "team",
		},
	}, merged)
}

func Test_machineWideFor(t *testing.T) {
	t.Run("returns the tool's marketplaces", func(t *testing.T) {
		// Arrange
		acme := agenticrc.Marketplace{
			Name: "acme",
			URL:  acmeURL,
		}
		copilotOnly := agenticrc.Marketplace{
			Name:  "team",
			URL:   teamURL,
			Tools: []string{"copilot"},
		}

		// Act
		result, err := machineWideFor([]agenticrc.Marketplace{acme, copilotOnly}, "claude")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []Marketplace{{
			Marketplace: acme,
			MachineWide: true,
		}}, result)
	})

	t.Run("allows a name twice for different tools", func(t *testing.T) {
		// Arrange
		acme := agenticrc.Marketplace{
			Name: "acme",
			URL:  acmeURL,
		}
		copilotOnly := agenticrc.Marketplace{
			Name:  "acme",
			URL:   teamURL,
			Tools: []string{"copilot"},
		}

		// Act
		result, err := machineWideFor([]agenticrc.Marketplace{copilotOnly, acme}, "claude")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []Marketplace{{
			Marketplace: acme,
			MachineWide: true,
		}}, result)
	})

	t.Run("refuses a name twice for one tool", func(t *testing.T) {
		// Arrange
		marketplaces := []agenticrc.Marketplace{
			{
				Name: "acme",
				URL:  acmeURL,
			},
			{
				Name: "acme",
				URL:  teamURL,
			},
		}

		// Act
		_, err := machineWideFor(marketplaces, "claude")

		// Assert
		assert.EqualError(t, err, `agentic.json: duplicate marketplace name "acme"`)
	})

	t.Run("refuses an invalid one", func(t *testing.T) {
		// Act
		_, err := machineWideFor([]agenticrc.Marketplace{{Name: "acme"}}, "claude")

		// Assert
		assert.EqualError(t, err, `agentic.json: marketplace "acme": url must not be empty`)
	})
}

func Test_addProjectMarketplace(t *testing.T) {
	acme := agenticrc.Marketplace{
		Name:    "acme",
		URL:     acmeURL,
		Plugins: []string{"dev"},
	}
	team := agenticrc.Marketplace{
		Name: "team",
		URL:  teamURL,
	}

	for _, tc := range []struct {
		name    string
		add     agenticrc.Marketplace
		want    []Marketplace
		wantErr string
	}{
		{
			name: "appends a new one",
			add: agenticrc.Marketplace{
				Name: "new",
				URL:  "https://git.example.test/new.git",
			},
			want: []Marketplace{
				{
					Marketplace: team,
					MachineWide: true,
				},
				{
					Marketplace: acme,
					MachineWide: true,
				},
				{
					Marketplace: agenticrc.Marketplace{
						Name: "new",
						URL:  "https://git.example.test/new.git",
					},
					ProjectName: "new",
				},
			},
		},
		{
			name: "same repo combines the plugins, also when another one has its name",
			add: agenticrc.Marketplace{
				Name:    "team",
				URL:     "git@git.example.test:acme.git",
				Plugins: []string{"dev", "lint"},
			},
			want: []Marketplace{
				{
					Marketplace: team,
					MachineWide: true,
				},
				{
					Marketplace: agenticrc.Marketplace{
						Name:    "acme",
						URL:     acmeURL,
						Plugins: []string{"dev", "lint"},
					},
					MachineWide: true,
					ProjectName: "team",
				},
			},
		},
		{
			name: "same name with another repo",
			add: agenticrc.Marketplace{
				Name: "acme",
				URL:  "https://git.example.test/new.git",
			},
			wantErr: `marketplace "acme": .agenticrc.toml and agentic.json list different repos`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			merged := []Marketplace{
				{
					Marketplace: team,
					MachineWide: true,
				},
				{
					Marketplace: acme,
					MachineWide: true,
				},
			}

			// Act
			result, err := addProjectMarketplace(merged, tc.add)

			// Assert
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, result)
		})
	}

	t.Run("refuses a name the project already lists", func(t *testing.T) {
		// Arrange
		merged := []Marketplace{{
			Marketplace: acme,
			ProjectName: "acme",
		}}
		other := agenticrc.Marketplace{
			Name: "acme",
			URL:  teamURL,
		}

		// Act
		_, err := addProjectMarketplace(merged, other)

		// Assert
		assert.EqualError(t, err, `duplicate marketplace name "acme"`)
	})
}

func TestSameRepo(t *testing.T) {
	const url = "https://git.example.test/acme/plugins.git"

	for _, tc := range []struct {
		name  string
		other string
		want  bool
	}{
		{
			name:  "ssh URL of the same repo",
			other: "git@git.example.test:acme/plugins.git",
			want:  true,
		},
		{
			name:  "another repo on the same host",
			other: "https://git.example.test/acme/other.git",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			same := SameRepo(url, tc.other)

			// Assert
			assert.Equal(t, tc.want, same)
		})
	}
}

func Test_repoID(t *testing.T) {
	for _, tc := range []struct {
		url  string
		want string
	}{
		{url: "https://git.example.test/acme/plugins.git", want: "git.example.test/acme/plugins"},
		{url: "https://user@Git.Example.test/acme/plugins/", want: "git.example.test/acme/plugins"},
		{url: "ssh://git@git.example.test/acme/plugins.git", want: "git.example.test/acme/plugins"},
		{url: "git@git.example.test:acme/plugins.git", want: "git.example.test/acme/plugins"},
		{url: "git.example.test:acme/plugins", want: "git.example.test/acme/plugins"},
		{url: "https://git.example.test:8443/acme/plugins", want: "git.example.test:8443/acme/plugins"},
		{url: "https://git.example.test:443/acme/plugins", want: "git.example.test/acme/plugins"},
		{url: "ssh://git@git.example.test:2222/acme/plugins", want: "git.example.test/acme/plugins"},
		{url: "git@git.example.test:Acme/Plugins.git", want: "git.example.test/acme/plugins"},
	} {
		t.Run(tc.url, func(t *testing.T) {
			// Act
			id := repoID(tc.url)

			// Assert
			assert.Equal(t, tc.want, id)
		})
	}
}
