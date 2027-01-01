package credentials

import (
	"github.com/dylanvgils/agentic-cli/internal/config/agenticrc"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

// presets maps a preset name to the hosts, headers and placeholder env it expands to.
var presets = map[string]preset{
	agenticrc.PresetAnthropic: {
		hosts:   []string{"api.anthropic.com"},
		headers: []string{"X-Api-Key"},
		env:     []string{"ANTHROPIC_API_KEY"},
	},
	agenticrc.PresetOpenAI: {
		hosts:   []string{"api.openai.com"},
		headers: []string{authorizationHeader},
		env:     []string{"OPENAI_API_KEY"},
	},
	agenticrc.PresetOpenRouter: {
		hosts:   []string{"openrouter.ai"},
		headers: []string{authorizationHeader},
		env:     []string{"OPENROUTER_API_KEY"},
	},
	agenticrc.PresetGitHub:  githubPreset(nil, nil),
	agenticrc.PresetCopilot: copilotPreset(),
	agenticrc.PresetDockerRegistry: {
		headers:        []string{authorizationHeader},
		registry:       true,
		exchangesToken: true,
	},
}

// dockerHubHosts are Docker Hub's names, whose logins work differently.
var dockerHubHosts = []string{
	"docker.io",
	"index.docker.io",
	"registry-1.docker.io",
	"auth.docker.io",
}

// preset is a named credential for a well-known service.
type preset struct {
	hosts   []string
	headers []string
	env     []string
	// tenant, when set, lets an entry set host
	tenant *tenant
	// registry marks a Docker registry login
	registry bool
	// exchangesToken marks hosts that swap the key for a token the tool sends instead
	exchangesToken bool
	// hostEnv is plain KEY=VALUE tool env for an entry's host
	hostEnv []string
	// format is the placeholder shape, empty for the default
	format sandbox.PlaceholderFormat
}

// tenant is a preset's per-tenant domain, e.g. ghe.com.
type tenant struct {
	// domain is what a host must be one label below
	domain string
	// hosts are templates with tenantHost
	hosts []string
	// env is set to the host
	env string
	// format is the placeholder shape the tenant's tools require
	format sandbox.PlaceholderFormat
}

// githubPreset returns the GitHub API preset plus extra hosts, and extra tenant host templates for a ghe.com tenant.
func githubPreset(hosts, tenantHosts []string) preset {
	allHosts := []string{
		"api.github.com",
		"github.com",
	}
	allTenantHosts := []string{
		tenantHost,
		"api." + tenantHost,
	}
	return preset{
		hosts:   append(allHosts, hosts...),
		headers: []string{authorizationHeader},
		env: []string{
			"GITHUB_TOKEN",
			"GH_TOKEN",
		},
		tenant: &tenant{
			domain: "ghe.com",
			hosts:  append(allTenantHosts, tenantHosts...),
			env:    "GH_HOST",
			format: sandbox.PlaceholderGitHubPAT,
		},
	}
}

// copilotPreset returns the GitHub preset plus the Copilot API and GitHub MCP server.
func copilotPreset() preset {
	hosts := []string{
		"api.githubcopilot.com",
		"api.individual.githubcopilot.com",
		"api.business.githubcopilot.com",
		"api.enterprise.githubcopilot.com",
	}
	tenantHosts := []string{"copilot-api." + tenantHost}

	p := githubPreset(hosts, tenantHosts)
	p.exchangesToken = true
	return p
}
