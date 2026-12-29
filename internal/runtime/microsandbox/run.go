package microsandbox

import (
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/infra/redact"
	"github.com/dylanvgils/agentic-cli/internal/infra/urlmatch"
	"github.com/dylanvgils/agentic-cli/internal/network/proxy"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

const (
	// routeNoProxy skips the proxy for loopback.
	routeNoProxy = "localhost,127.0.0.1"

	// netRuleFlag is msb's flag for one egress rule.
	netRuleFlag = "net-rule"

	// netPublic is msb's public-internet-only profile.
	netPublic = "public"

	// statVirtOff makes modes and symlinks real on the host.
	statVirtOff = "stat-virt=off"
)

// hostRe matches a hostname of two or more labels, so msb can't read an entry as a group (public), CIDR, IP or port.
var hostRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

// ProxyRoute sends a run through agentic-proxy on the host instead of msb's rules; the proxy injects credentials.
type ProxyRoute struct {
	// Port is the proxy's host loopback port.
	Port string
	// Token is proxy.AuthUser's password.
	Token redact.String
	// CAPEM is the proxy CA, nil when it doesn't decrypt.
	CAPEM []byte
	// Env is the guest's credential placeholders and host env.
	Env []string
	// Logins are the guest's docker registry logins.
	Logins []sandbox.RegistryLogin
}

// Run runs rs in a VM with msb enforcing the allowlist; the image must already be loaded.
func (c *Client) Run(rs sandbox.RunSpec) error {
	return c.run(rs, nil)
}

// RunThroughProxy runs rs in a VM routed through agentic-proxy; the image must already be loaded.
func (c *Client) RunThroughProxy(rs sandbox.RunSpec, route ProxyRoute) error {
	return c.run(rs, &route)
}

// DryRun prints the `msb run` command Run would run, starting nothing.
func (c *Client) DryRun(rs sandbox.RunSpec) error {
	return dryRun(rs, nil)
}

// DryRunThroughProxy prints the `msb run` command RunThroughProxy would run, starting nothing.
func (c *Client) DryRunThroughProxy(rs sandbox.RunSpec, route ProxyRoute) error {
	return dryRun(rs, &route)
}

// run runs rs, through route when set.
func (c *Client) run(rs sandbox.RunSpec, route *ProxyRoute) error {
	if err := rs.RunID.Validate(); err != nil {
		return err
	}

	placeholders, err := nativePlaceholders(rs, route)
	if err != nil {
		return err
	}
	hidden, err := hiddenEnv(rs, route, placeholders)
	if err != nil {
		return err
	}
	envArgs, envConf, err := envArgsWithConf(rs, hidden)
	if err != nil {
		return err
	}
	defer removeRunFile(envConf)

	credArgs, secretConf, err := credentialArgs(rs, placeholders)
	if err != nil {
		return err
	}
	defer removeRunFile(secretConf)

	args, err := buildRunArgs(rs, envArgs, credArgs, route)
	if err != nil {
		return err
	}

	// Set agentic startup messages apart from the tool output
	logging.Separate()
	env := processEnv(rs, route, hidden)
	return c.runner.RunInteractive(env, args...)
}

// endpoint returns the proxy as the guest reaches it.
func (r *ProxyRoute) endpoint() sandbox.ProxyEndpoint {
	return sandbox.ProxyEndpoint{
		Host:     toolimage.MicrosandboxHostAlias,
		Port:     r.Port,
		User:     proxy.AuthUser,
		Password: r.Token,
	}
}

// env returns the guest's proxy and integration env.
func (r *ProxyRoute) env(integrations []string) []string {
	if r == nil {
		return nil
	}

	endpoint := r.endpoint()
	proxyURL := endpoint.URL()
	env := sandbox.ProxyEnv(proxyURL, routeNoProxy)
	if len(r.CAPEM) > 0 {
		env = append(env, sandbox.EnvEntry(sandbox.ProxyCAEnvName, string(r.CAPEM)))
	}
	return append(env, sandbox.IntegrationEnv(integrations, endpoint)...)
}

// hiddenEnv returns the guest env kept out of args: the proxy env and docker client config.
func hiddenEnv(rs sandbox.RunSpec, route *ProxyRoute, placeholders map[string]string) ([]string, error) {
	env := route.env(rs.Egress.Integrations)
	config := dockerConfig(rs, route, placeholders)
	if config.Empty() {
		return env, nil
	}

	content, err := config.JSON()
	if err != nil {
		return nil, err
	}
	encoded := base64.StdEncoding.EncodeToString(content)
	return append(env, sandbox.EnvEntry(sandbox.DockerConfigDataEnv, encoded)), nil
}

// dockerConfig returns the guest's docker client config, empty when its entrypoint won't run.
func dockerConfig(rs sandbox.RunSpec, route *ProxyRoute, placeholders map[string]string) sandbox.DockerConfig {
	if !rs.Dind.Enabled || (rs.SkipEntrypoint && !rs.HasRegistryLogins()) {
		return sandbox.DockerConfig{}
	}
	if route == nil {
		return sandbox.DockerConfig{Logins: nativeLogins(rs.Credentials, placeholders)}
	}

	endpoint := route.endpoint()
	return sandbox.DockerConfig{
		ProxyURL: endpoint.URL(),
		NoProxy:  routeNoProxy,
		Logins:   route.Logins,
	}
}

// nativeLogins returns creds' registry logins with their placeholders.
func nativeLogins(creds []sandbox.Credential, placeholders map[string]string) []sandbox.RegistryLogin {
	var logins []sandbox.RegistryLogin
	for _, cred := range creds {
		if cred.IsRegistryLogin() {
			logins = append(logins, cred.RegistryLogin(placeholders[cred.Name]))
		}
	}
	return logins
}

// dryRun prints rs's `msb run` command, through route when set, with stand-ins for the conf files.
func dryRun(rs sandbox.RunSpec, route *ProxyRoute) error {
	if err := rs.RunID.Validate(); err != nil {
		return err
	}

	placeholders, err := nativePlaceholders(rs, route)
	if err != nil {
		return err
	}
	hidden, err := hiddenEnv(rs, route, placeholders)
	if err != nil {
		return err
	}
	envArgs, refs := buildEnvArgs(rs, hidden)
	if len(refs) > 0 {
		envArgs = append(envArgs, arg("runtime-conf", dryRunEnvConfPlaceholder))
	}

	credArgs := dryRunCredentialArgs(rs, placeholders)

	args, err := buildRunArgs(rs, envArgs, credArgs, route)
	if err != nil {
		return err
	}
	sandbox.PrintDryRun("tool VM", "msb", args)
	return nil
}

// processEnv returns msb's own env: the hidden guest env and, without route, the secrets.
func processEnv(rs sandbox.RunSpec, route *ProxyRoute, hidden []string) []string {
	env := guestProcessEnv(hidden)
	if route != nil {
		return env
	}
	return append(env, credentialEnv(rs)...)
}

// removeRunFile removes a conf file written for the run, if any.
func removeRunFile(path string) {
	if path != "" {
		_ = os.Remove(path)
	}
}

// buildRunArgs assembles the `msb run` args for rs.
func buildRunArgs(rs sandbox.RunSpec, envArgs, credArgs []string, route *ProxyRoute) ([]string, error) {
	limitArgs, err := buildLimitArgs(rs.Limits)
	if err != nil {
		return nil, err
	}

	networkArgs, err := buildNetworkArgs(rs.Egress, route)
	if err != nil {
		return nil, err
	}

	entrypointArgs, toolArgs, err := buildEntrypointArgs(rs)
	if err != nil {
		return nil, err
	}

	// --quiet hides msb's startup progress bars, not the tool's output
	args := []string{
		"run",
		arg("quiet"),
		arg("label", projectLabel),
		arg("label", runLabel(rs.RunID)),
	}
	args = append(args, diskLabelArgs(rs.Mounts)...)
	args = append(args, limitArgs...)
	args = append(args, envArgs...)
	args = append(args, buildVolumeArgs(rs)...)
	args = append(args, credArgs...)
	if route != nil {
		args = append(args, sandbox.RepeatArg("env", route.Env)...)
	}
	args = append(args, networkArgs...)
	args = append(args, buildPortArgs(rs)...)
	args = append(args, buildDockerArgs(rs)...)
	args = append(args, entrypointArgs...)
	args = append(args, rs.Image)

	if len(toolArgs) > 0 {
		args = append(args, "--")
		args = append(args, toolArgs...)
	}
	return args, nil
}

// buildLimitArgs maps the CPU and memory limits to msb flags; msb takes whole CPUs, so fractions round up.
func buildLimitArgs(limits sandbox.ResourceLimits) ([]string, error) {
	var args []string

	if limits.CPUs != "" {
		cpus, err := strconv.ParseFloat(limits.CPUs, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid cpus %q: %w", limits.CPUs, err)
		}
		wholeCPUs := int(math.Ceil(cpus))
		args = append(args, arg("cpus", strconv.Itoa(wholeCPUs)))
	}

	// msb spells units in upper case (512M, 4G)
	if limits.Memory != "" {
		args = append(args, arg("memory", strings.ToUpper(limits.Memory)))
	}

	return args, nil
}

// buildVolumeArgs maps the bind mounts and named volumes to mount flags.
func buildVolumeArgs(rs sandbox.RunSpec) []string {
	args := make([]string, 0, len(rs.Mounts))
	for _, m := range rs.Mounts {
		if m.Named {
			args = append(args, namedVolumeArg(m))
		} else {
			args = append(args, mountArg(m))
		}
	}
	return args
}

// buildPortArgs publishes each port on the host's loopback, explicit so a global default can't widen it.
func buildPortArgs(rs sandbox.RunSpec) []string {
	var args []string
	for _, port := range rs.Ports {
		args = append(args, arg("port", sandbox.PortLoopback+":"+port.String()))
	}
	return args
}

// nativePlaceholders draws the placeholders msb swaps; none through route.
func nativePlaceholders(rs sandbox.RunSpec, route *ProxyRoute) (map[string]string, error) {
	if route != nil {
		return nil, nil
	}
	return newPlaceholders(rs.Credentials)
}

// credentialArgs returns the credential flags and the --secret-conf file the caller must remove.
func credentialArgs(rs sandbox.RunSpec, placeholders map[string]string) (args []string, confPath string, err error) {
	if len(placeholders) == 0 {
		return nil, "", nil
	}

	confPath, err = writeSecretConf(rs.RunID, rs.Credentials, placeholders)
	if err != nil {
		return nil, "", err
	}
	return buildCredentialArgs(rs, placeholders, confPath), confPath, nil
}

// dryRunCredentialArgs returns credentialArgs' flags with a stand-in for the secret file, writing none.
func dryRunCredentialArgs(rs sandbox.RunSpec, placeholders map[string]string) []string {
	if len(placeholders) == 0 {
		return nil
	}
	return buildCredentialArgs(rs, placeholders, dryRunSecretConfPlaceholder)
}

// buildCredentialArgs returns the --secret-conf flag plus --env flags giving each alias its credential's placeholder
// and setting its host env.
func buildCredentialArgs(rs sandbox.RunSpec, placeholders map[string]string, secretConf string) []string {
	args := []string{arg("secret-conf", secretConf)}
	for _, cred := range rs.Credentials {
		env := make([]string, 0, len(cred.Aliases)+len(cred.HostEnv))
		for _, alias := range cred.Aliases {
			env = append(env, sandbox.EnvEntry(alias, placeholders[cred.Name]))
		}
		env = append(env, cred.HostEnv...)
		args = append(args, sandbox.RepeatArg("env", env)...)
	}
	return args
}

// buildNetworkArgs makes msb deny all egress but DNS and the allowlist on proxy.DefaultPorts, intercepting HTTPS so
// strict mode can check each request's host; msb keeps no log of what it denies, so it can't run in monitor mode. A route
// allows only the proxy's port, so a tool ignoring the proxy env reaches nothing. Proxy off names an msb profile.
func buildNetworkArgs(policy sandbox.EgressPolicy, route *ProxyRoute) ([]string, error) {
	switch {
	case policy.Mode == sandbox.EgressOff:
		return []string{arg("net", netPublic)}, nil
	case route != nil:
		return []string{arg("net-default-egress", "deny"), arg(netRuleFlag, "allow@host:tcp:"+route.Port)}, nil
	case policy.Mode == sandbox.EgressMonitor:
		return nil, errors.New("msb can't run the proxy in monitor mode")
	}

	targets, err := netRuleTargets(policy.WholeHosts())
	if err != nil {
		return nil, err
	}

	args := []string{arg("net-default-egress", "deny"), arg("tls-intercept"), arg(netRuleFlag, "allow@dns")}
	for _, target := range targets {
		for _, port := range proxy.DefaultPorts {
			args = append(args, arg(netRuleFlag, "allow@"+target+":tcp:"+port))
		}
	}
	return args, nil
}

// netRuleTargets turns allowlist entries into sorted, unique msb rule targets, skipping blank ones.
func netRuleTargets(allow []string) ([]string, error) {
	var targets []string
	for _, entry := range allow {
		target, err := netRuleTarget(entry)
		if err != nil {
			return nil, err
		}
		if target != "" {
			targets = append(targets, target)
		}
	}

	slices.Sort(targets)
	return slices.Compact(targets), nil
}

// netRuleTarget turns an allowlist entry into an msb rule target, or "" for a blank one: a ".example.test" or
// "*.example.test" entry becomes "*.example.test", which msb matches against the domain and its subdomains. It refuses
// an entry that isn't a hostname, since msb would read it as something broader, like a group or a CIDR.
func netRuleTarget(entry string) (string, error) {
	trimmed := strings.TrimSpace(entry)
	host := urlmatch.NormalizeHost(trimmed)
	if host == "" {
		return "", nil
	}

	domain, wildcard := strings.CutPrefix(host, "*.")
	if !wildcard {
		domain, wildcard = strings.CutPrefix(host, ".")
	}
	if !hostRe.MatchString(domain) {
		return "", fmt.Errorf("msb can't allow %q: allowed_hosts entries must be hostnames like api.example.test or .example.test", entry)
	}

	if wildcard {
		return "*." + domain, nil
	}
	return domain, nil
}

// buildDockerArgs gives dockerd its own ext4 disk, so its overlay layers don't sit on the guest's OverlayFS, and starts it
// as PID 1; rs.Image must be a dockerd image.
func buildDockerArgs(rs sandbox.RunSpec) []string {
	if !rs.Dind.Enabled {
		return nil
	}
	return []string{
		arg("mount-owned", "/var/lib/docker:kind=disk,size="+DockerDisk),
		arg("init", toolimage.DockerdInit),
	}
}

// buildEntrypointArgs returns the entrypoint flags and remaining tool args when rs skips the image's entrypoint. A
// registry login keeps the dockerd one, as it writes the login.
func buildEntrypointArgs(rs sandbox.RunSpec) (args, rest []string, err error) {
	if !rs.SkipEntrypoint {
		return nil, rs.ToolArgs, nil
	}
	if len(rs.ToolArgs) == 0 {
		return nil, nil, errors.New("skipping the entrypoint on microsandbox needs a command")
	}
	if rs.Dind.Enabled && rs.HasRegistryLogins() {
		args = []string{
			sandbox.EnvArg(sandbox.SkipEntrypointEnv, "1"),
			arg("entrypoint", toolimage.DockerdEntrypoint),
		}
		return args, rs.ToolArgs, nil
	}
	return []string{arg("entrypoint", rs.ToolArgs[0])}, rs.ToolArgs[1:], nil
}

// credentialEnv returns NAME=secret for each credential, for the msb process only: msb reads secrets from its own env, so they never reach its args.
func credentialEnv(rs sandbox.RunSpec) []string {
	env := make([]string, 0, len(rs.Credentials))
	for _, cred := range rs.Credentials {
		env = append(env, sandbox.EnvEntry(cred.Name, cred.Secret.Reveal()))
	}
	return env
}

// mountArg maps a bind mount to --mount-file or --mount-dir, keeping only the ro option.
func mountArg(m sandbox.Mount) string {
	flag := "mount-dir"
	if info, err := os.Stat(m.Source); err == nil && !info.IsDir() {
		flag = "mount-file"
	}

	value := mountValue(m, m.Source, statVirtOff)
	return arg(flag, value)
}

// namedVolumeArg maps m to --mount-named, on its disk or owned by the host user.
func namedVolumeArg(m sandbox.Mount) string {
	if m.Disk {
		disk := diskVolumeName(m)
		return diskMountArg(disk, m.Target)
	}

	owner := ownerOptions()
	value := mountValue(m, volumePrefix+m.Source, owner)
	return arg("mount-named", value)
}

// mountValue returns msb's SOURCE:TARGET:OPTIONS for m.
func mountValue(m sandbox.Mount, source, options string) string {
	if m.ReadOnly {
		options = "ro," + options
	}
	return source + ":" + m.Target + ":" + options
}

// ownerOptions returns msb's mount owner options for the host uid/gid, which the image user is created with.
func ownerOptions() string {
	host := platform.HostUser()
	return fmt.Sprintf("uid=%d,gid=%d", host.UID, host.GID)
}
