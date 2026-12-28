package precedence

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMarketplaces(t *testing.T) {
	const (
		acmeURL = "https://git.example.test/acme.git"
		teamURL = "https://git.example.test/team.git"
	)
	acme := agenticrc.Marketplace{Name: "acme", URL: acmeURL, Plugins: []string{"dev"}}
	team := agenticrc.Marketplace{Name: "team", URL: teamURL}

	for _, tc := range []struct {
		name        string
		machineWide []agenticrc.Marketplace
		project     []agenticrc.Marketplace
		want        []Marketplace
		wantErr     string
	}{
		{
			name: "none configured",
		},
		{
			name:        "machine-wide ones come first",
			machineWide: []agenticrc.Marketplace{acme},
			project:     []agenticrc.Marketplace{team},
			want: []Marketplace{
				{Marketplace: acme, MachineWide: true},
				{Marketplace: team, ProjectName: "team"},
			},
		},
		{
			name:        "same url keeps the machine-wide name and combines the plugins",
			machineWide: []agenticrc.Marketplace{acme},
			project:     []agenticrc.Marketplace{{Name: "other", URL: acmeURL, Plugins: []string{"dev", "lint"}}},
			want: []Marketplace{
				{
					Marketplace: agenticrc.Marketplace{Name: "acme", URL: acmeURL, Plugins: []string{"dev", "lint"}},
					MachineWide: true,
					ProjectName: "other",
				},
			},
		},
		{
			name:        "same url wins over an earlier entry with the same name",
			machineWide: []agenticrc.Marketplace{team, acme},
			project:     []agenticrc.Marketplace{{Name: "team", URL: acmeURL}},
			want: []Marketplace{
				{Marketplace: team, MachineWide: true},
				{Marketplace: acme, MachineWide: true, ProjectName: "team"},
			},
		},
		{
			name:        "same name with another url",
			machineWide: []agenticrc.Marketplace{acme},
			project:     []agenticrc.Marketplace{{Name: "acme", URL: teamURL}},
			wantErr:     `marketplace "acme": .agenticrc.toml and agentic.json list different urls`,
		},
		{
			name:        "a machine-wide one for another tool doesn't count",
			machineWide: []agenticrc.Marketplace{{Name: "acme", URL: teamURL, Tools: []string{"copilot"}}},
			project:     []agenticrc.Marketplace{acme},
			want:        []Marketplace{{Marketplace: acme, ProjectName: "acme"}},
		},
		{
			name:        "invalid machine-wide one",
			machineWide: []agenticrc.Marketplace{{Name: "acme"}},
			wantErr:     `agentic.json: marketplace "acme": url must not be empty`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			rc := &agenticrc.Config{Marketplaces: tc.project}

			// Act
			merged, err := Marketplaces(tc.machineWide, rc, "claude")

			// Assert
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, merged)
		})
	}
}
