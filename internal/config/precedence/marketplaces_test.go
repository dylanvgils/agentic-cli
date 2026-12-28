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
			name: "same url combines the plugins, also when another one has its name",
			add: agenticrc.Marketplace{
				Name:    "team",
				URL:     acmeURL,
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
			name: "same name with another url",
			add: agenticrc.Marketplace{
				Name: "acme",
				URL:  "https://git.example.test/new.git",
			},
			wantErr: `marketplace "acme": .agenticrc.toml and agentic.json list different urls`,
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
}
