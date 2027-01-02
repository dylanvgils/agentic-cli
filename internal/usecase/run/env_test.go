package run

import (
	"testing"

	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_runEnv(t *testing.T) {
	for _, tc := range []struct {
		name         string
		marketplaces []agenticrc.Marketplace
		names        []string
		want         []string
	}{
		{
			name: "plugins of the tool's marketplaces are listed",
			marketplaces: []agenticrc.Marketplace{
				{Name: "acme", Plugins: []string{"dev", "lint"}},
				{Name: "other", Plugins: []string{"skipped"}, Tools: []string{"copilot"}},
				{Name: "team", Plugins: []string{"docs"}},
			},
			names: []string{"acme", "team"},
			want: []string{
				"AGENTIC_MARKETPLACES=acme,team",
				"AGENTIC_MARKETPLACE_PLUGINS=acme/dev,acme/lint,team/docs",
			},
		},
		{
			name:         "no plugins leaves the plugins var out",
			marketplaces: []agenticrc.Marketplace{{Name: "acme"}},
			names:        []string{"acme"},
			want:         []string{"AGENTIC_MARKETPLACES=acme"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			c := marketplaceRun(t, t.TempDir(), &agenticrc.Config{Marketplaces: tc.marketplaces})

			// Act
			env, err := runEnv(c, runFiles{}, mountSet{}, tc.names)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, env)
		})
	}
}

func Test_validateEnv(t *testing.T) {
	for _, tc := range []struct {
		name         string
		env          string
		proxy        bool
		dind         bool
		integrations []string
		wantErr      string
	}{
		{name: "accepts ordinary KEY=VALUE", env: "MAVEN_OPTS=-Dfoo=bar"},
		{name: "accepts bare KEY", env: "CI"},
		{name: "accepts proxy var when proxy disabled", env: "HTTP_PROXY=http://my-corp-proxy"},
		{name: "rejects proxy var when proxy enabled", env: "HTTP_PROXY=http://evil", proxy: true, wantErr: `"HTTP_PROXY" is set by the egress proxy`},
		{name: "accepts docker var when dind disabled", env: "DOCKER_HOST=tcp://build-host:2376"},
		{name: "rejects docker var when dind enabled", env: "DOCKER_CERT_PATH=/tmp", dind: true, wantErr: "DOCKER_CERT_PATH"},
		{
			name:         "rejects a var a proxy integration sets",
			env:          "GRADLE_OPTS=-Dexample",
			proxy:        true,
			integrations: []string{"gradle"},
			wantErr:      `"GRADLE_OPTS" is managed by agentic`,
		},
		{name: "accepts a var no proxy integration sets", env: "GRADLE_OPTS=-Dexample", proxy: true},
		{name: "rejects bare reserved name regardless of proxy", env: "TOOL_HOME", wantErr: "TOOL_HOME"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			err := validateEnv([]string{tc.env}, tc.proxy, tc.dind, tc.integrations)

			// Assert
			if tc.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tc.wantErr)
		})
	}
}
