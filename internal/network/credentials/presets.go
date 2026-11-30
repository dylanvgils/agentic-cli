package credentials

// tenantHost is replaced by an entry's host in a tenant's host templates.
const tenantHost = "{host}"

// presets maps a preset name to the hosts, headers and placeholder env it expands to.
var presets = map[string]preset{
	"anthropic": {
		hosts:   []string{"api.anthropic.com"},
		headers: []string{"X-Api-Key"},
		env:     []string{"ANTHROPIC_API_KEY"},
	},
	"openai": {
		hosts:   []string{"api.openai.com"},
		headers: []string{"Authorization"},
		env:     []string{"OPENAI_API_KEY"},
	},
	"github": {
		hosts: []string{
			"api.github.com",
			"github.com",
			// Copilot API and remote GitHub MCP server, so Copilot's requests with its /login token pass the allowlist;
			// injection doesn't authenticate Copilot (github/copilot-cli#2431)
			"api.githubcopilot.com",
			"api.individual.githubcopilot.com",
			"api.business.githubcopilot.com",
			"api.enterprise.githubcopilot.com",
		},
		headers: []string{"Authorization"},
		env:     []string{"GITHUB_TOKEN", "GH_TOKEN"},
		tenant: &tenant{
			domain: "ghe.com",
			hosts: []string{
				tenantHost,
				"api." + tenantHost,
				"copilot-api." + tenantHost,
			},
			env: "GH_HOST",
		},
	},
}

// preset is a named credential for a well-known service.
type preset struct {
	hosts   []string
	headers []string
	env     []string
	// tenant, when set, lets an entry's host replace hosts with the tenant's
	tenant *tenant
	// hostEnv is the plain KEY=VALUE tool env expand sets for an entry's host
	hostEnv []string
}

// tenant is a preset's dedicated-domain variant, e.g. GHE.com data residency.
type tenant struct {
	// domain is what a host must be one label below
	domain string
	// hosts are templates with tenantHost
	hosts []string
	// env is set to the host in the tool
	env string
}
