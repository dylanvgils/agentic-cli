package docker

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/image/sidecars"
	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/infra/platform"
	"github.com/dylanvgils/agentic-cli/internal/infra/redact"
	"github.com/dylanvgils/agentic-cli/internal/network/proxy"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

const (
	// proxyCredentialsDir is proxyCredentialsSubdir inside the proxy container.
	proxyCredentialsDir = proxyRunMountDir + "/" + proxyCredentialsSubdir

	// proxyLogMountDir is where the run's log file is mounted inside the proxy.
	proxyLogMountDir = "/var/log/agentic-proxy"

	// dryRunClientNetsPlaceholder stands in for the run network's subnets in dry-run output, as the network isn't created.
	dryRunClientNetsPlaceholder = "<proxy network subnets>"

	// dryRunTokenFilePlaceholder stands in for a published proxy's token env file in dry-run output, as it isn't written.
	dryRunTokenFilePlaceholder = "<auth token file>"
)

// proxyHandle identifies the per-run proxy sidecar container, host-side access log, injected credentials, the run
// network's subnets that may use them, and the run's CA the proxy signs with.
type proxyHandle struct {
	client    *Client
	id        sandbox.RunID
	container string
	// owner is the tool container, or a pidOwner for a published proxy
	owner       string
	logPath     string
	monitor     bool
	credentials []proxy.Credential
	rules       []proxy.Rule
	// credentialEnv is the tool's placeholder and host env
	credentialEnv []string
	// logins are the docker client's registry logins
	logins []sandbox.RegistryLogin
	// integrationEnv is the proxy integrations' env
	integrationEnv []string
	clientNets     []string
	// token is the auth token clients of a published proxy send; empty for a sidecar on the run network
	token redact.String
	// ca is the run's CA, set when the proxy decrypts
	ca *sandbox.ProxyCA
	// user runs the proxy and owns its credential files, the same as the tool
	user platform.User
}

// newProxyHandle derives the per-run proxy resource names and credential placeholders without creating any docker
// resources, so it is safe for dry runs.
func (c *Client) newProxyHandle(rs toolRun) (proxyHandle, error) {
	if rs.User == nil {
		return proxyHandle{}, errNoHostUser
	}

	creds, credentialEnv, err := proxyCredentials(rs.Credentials)
	if err != nil {
		return proxyHandle{}, err
	}

	rules, err := proxyRules(rs.Egress.Rules)
	if err != nil {
		return proxyHandle{}, err
	}

	h := proxyHandle{
		client:         c,
		id:             rs.RunID,
		container:      proxyContainerName(rs.RunID),
		owner:          rs.container,
		logPath:        rs.proxyLog,
		monitor:        rs.Egress.Mode == sandbox.EgressMonitor,
		credentials:    creds,
		rules:          rules,
		credentialEnv:  credentialEnv,
		logins:         registryLogins(rs.Credentials, creds),
		integrationEnv: sandbox.IntegrationEnv(rs.Egress.Integrations, sidecarEndpoint()),
		ca:             rs.Egress.CA,
		user:           *rs.User,
	}
	if err := h.checkCA(); err != nil {
		return proxyHandle{}, err
	}
	return h, nil
}

// published reports whether the proxy is published on a host port for a runtime outside Docker, instead of joining a run network.
func (h proxyHandle) published() bool {
	return h.token != ""
}

// decrypts reports whether the proxy terminates TLS, for credentials or path rules, and so needs a CA.
func (h proxyHandle) decrypts() bool {
	return len(proxy.DecryptedHosts(h.credentials, h.rules)) > 0
}

// checkCA refuses a decrypting proxy without the run's CA.
func (h proxyHandle) checkCA() error {
	if h.decrypts() && h.ca == nil {
		return errors.New("the proxy decrypts but the run has no proxy CA")
	}
	return nil
}

// toolEnvArgs returns the --env flags the tool needs with this proxy: its URL, CA trust, placeholders and integrations.
func (h proxyHandle) toolEnvArgs(dind bool) []string {
	return slices.Concat(
		proxyEnvArgs(dind),
		h.trustArgs(),
		sandbox.RepeatArg("env", slices.Concat(h.credentialEnv, h.integrationEnv)),
	)
}

// proxyEnvArgs returns the --env flags pointing the tool at the proxy, keyed on the static
// tools.ProxyHostAlias so the URL is stable despite the container name being randomized per run.
// NO_PROXY excludes loopback (and the dind sidecar) only - not a security boundary; the internal network blocks every other route.
func proxyEnvArgs(dind bool) []string {
	noProxy := loopbackNoProxy
	if dind {
		// Otherwise the docker CLI would route DOCKER_HOST through the proxy
		noProxy += "," + dindHostAlias
	}
	return sandbox.RepeatArg("env", sandbox.ProxyEnv(proxyURL, noProxy))
}

// startProxy creates, boots and connects h's proxy; it fails if interrupt fired meanwhile.
func (c *Client) startProxy(h proxyHandle, rs toolRun, interrupt <-chan os.Signal) (proxyHandle, error) {
	logging.Info("starting egress proxy...")
	h, err := c.createProxy(h, rs)
	if err != nil {
		return proxyHandle{}, err
	}

	if err := h.boot(); err != nil {
		return proxyHandle{}, err
	}

	select {
	case <-interrupt:
		return proxyHandle{}, fmt.Errorf("interrupted while starting egress proxy")
	default:
	}
	return h, nil
}

// createProxy prepares the egress network and log file and creates h's proxy container without starting it.
func (c *Client) createProxy(h proxyHandle, rs toolRun) (proxyHandle, error) {
	if err := c.ensureEgressNetwork(); err != nil {
		return proxyHandle{}, err
	}

	h, err := c.withClientNets(h, rs)
	if err != nil {
		return proxyHandle{}, err
	}

	if err := h.createLogFile(); err != nil {
		return proxyHandle{}, err
	}

	tokenFile, removeTokenFile, err := h.writeTokenFile()
	if err != nil {
		return proxyHandle{}, err
	}
	defer removeTokenFile()

	if _, err := c.run(h.createArgs(rs, tokenFile)...); err != nil {
		return proxyHandle{}, fmt.Errorf("create proxy: %w", err)
	}
	return h, nil
}

// withClientNets returns h admitting only rs's run network, as the proxy also joins the shared egress network; a
// published proxy admits by token instead.
func (c *Client) withClientNets(h proxyHandle, rs toolRun) (proxyHandle, error) {
	if h.published() {
		return h, nil
	}

	nets, err := c.networkSubnets(rs.network)
	if err != nil {
		return proxyHandle{}, err
	}
	h.clientNets = nets
	return h, nil
}

// dryRunProxy prints the proxy command and returns the tool's proxy env without provisioning anything.
func (c *Client) dryRunProxy(rs toolRun) (proxyEnv []string, err error) {
	handle, err := c.newProxyHandle(rs)
	if err != nil {
		return nil, err
	}

	// The real CA cert would print as a long PEM the command never uses
	if handle.ca != nil {
		handle.ca = &sandbox.ProxyCA{CertPEM: []byte(dryRunCAPlaceholder)}
	}

	// Shows no secrets: those are only copied in before start
	sandbox.PrintDryRun("egress proxy", "docker", handle.createArgs(rs, ""))
	sandbox.PrintDryRun("egress network", "docker", handle.connectArgs())

	return handle.toolEnvArgs(rs.Dind.Enabled), nil
}

// launchProxy starts rs's proxy sidecar.
func (c *Client) launchProxy(rs toolRun, interrupt <-chan os.Signal) (proxyHandle, error) {
	h, err := c.newProxyHandle(rs)
	if err != nil {
		return proxyHandle{}, err
	}

	return c.startProxy(h, rs, interrupt)
}

// createArgs builds the `docker create` arguments for the hardened proxy sidecar: on the run network it registers
// tools.ProxyHostAlias so tool config can reference a stable hostname, and published it joins the egress network
// directly with its port on host loopback, reading its token from tokenFile so the token never shows in process args.
func (h proxyHandle) createArgs(rs toolRun, tokenFile string) []string {
	// No --rm, so a proxy that exits on start keeps its logs for checkStarted
	args := []string{
		"create",
		readOnlyFlag,
		pullNeverFlag,
		arg("name", h.container),
	}
	args = append(args, h.networkArgs(rs)...)
	args = append(args, h.hardeningArgs()...)
	args = append(args, h.settingsArgs()...)
	args = append(args, h.clientAuthArgs(tokenFile)...)
	args = append(args, h.credentialArgs()...)
	return append(args, sidecars.ProxyImage)
}

// networkArgs joins a published proxy to the egress network on a loopback port, else the run network under its alias.
func (h proxyHandle) networkArgs(rs toolRun) []string {
	if h.published() {
		return []string{
			arg("network", networkName),
			arg("publish", sandbox.PortLoopback+"::"+sidecars.ProxyPort),
		}
	}
	return []string{
		arg("network", rs.network),
		// Aliases are per network, so concurrent runs can share it
		arg("network-alias", sidecars.ProxyHostAlias),
	}
}

// hardeningArgs returns the limit, privilege, user and label args.
func (h proxyHandle) hardeningArgs() []string {
	limits := sandbox.DefaultLimits
	args := []string{
		// Go waits 5s per lost DNS query by default
		arg("dns-option", "timeout:1"),
		arg("dns-option", "attempts:3"),
		arg("pids-limit", limits.PidsLimit),
		arg("memory", limits.Memory),
		arg("cap-drop", "ALL"),
		arg("security-opt", "no-new-privileges:true"),
		arg("user", h.user.String()),
		label(sandbox.LabelProject, sandbox.LabelProjectVal),
	}
	return append(args, ownerLabels(h.owner, h.id)...)
}

// settingsArgs passes the proxy its listen address, rules, mode and log file.
func (h proxyHandle) settingsArgs() []string {
	containerLog := proxyLogMountDir + "/" + filepath.Base(h.logPath)
	_, tzOffset := time.Now().Zone()
	// Validated plain data, so it always marshals
	rulesJSON, _ := json.Marshal(h.rules)

	return []string{
		sandbox.EnvArg(proxy.EnvAddr, ":"+sidecars.ProxyPort),
		sandbox.EnvArg(proxy.EnvRules, string(rulesJSON)),
		sandbox.EnvArg(proxy.EnvLog, containerLog),
		sandbox.EnvArg(proxy.EnvTZOffset, strconv.Itoa(tzOffset)),
		sandbox.EnvArg(proxy.EnvMonitor, strconv.FormatBool(h.monitor)),
		// Only this run's file, so the proxy can't touch other logs
		arg("volume", h.logPath+":"+containerLog),
	}
}

// clientAuthArgs admits clients by the token in tokenFile when published, else by the run network's subnets.
func (h proxyHandle) clientAuthArgs(tokenFile string) []string {
	if h.published() {
		if tokenFile == "" {
			tokenFile = dryRunTokenFilePlaceholder
		}
		return []string{arg("env-file", tokenFile)}
	}

	clientNets := strings.Join(h.clientNets, ",")
	if clientNets == "" {
		clientNets = dryRunClientNetsPlaceholder
	}
	return []string{sandbox.EnvArg(proxy.EnvClientNets, clientNets)}
}

// credentialArgs points a decrypting proxy at the CA and credential files copyCredentials puts in its volume.
func (h proxyHandle) credentialArgs() []string {
	if !h.decrypts() {
		return nil
	}
	return []string{
		sandbox.EnvArg(proxy.EnvCADir, proxyCredentialsDir),
		sandbox.EnvArg(proxy.EnvCredentials, proxyCredentialsDir+"/"+proxyCredentialsFile),
		// Anonymous, so it is removed with the container; the proxy deletes the secret files once loaded
		arg("volume", proxyRunMountDir),
	}
}

// connectArgs builds the `docker network connect` arguments joining the proxy to the shared egress network.
func (h proxyHandle) connectArgs() []string {
	return []string{"network", "connect", networkName, h.container}
}

// createLogFile creates the run's empty log file, so Docker bind-mounts a file instead of creating a root-owned dir.
func (h proxyHandle) createLogFile() error {
	f, err := os.OpenFile(h.logPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, hostfs.Private.File())
	if err != nil {
		return fmt.Errorf("create proxy log: %w", err)
	}
	return f.Close()
}

// boot copies in the credentials, starts the created proxy and connects it to the egress network unless published;
// the caller removes the container on failure.
func (h proxyHandle) boot() error {
	if err := h.copyCredentials(); err != nil {
		return err
	}

	if _, err := h.client.run("start", h.container); err != nil {
		return fmt.Errorf("start proxy: %w", err)
	}
	if err := h.checkStarted(); err != nil {
		return err
	}

	// A published proxy is on the egress network already
	if h.published() {
		return nil
	}
	if _, err := h.client.run(h.connectArgs()...); err != nil {
		return fmt.Errorf("connect proxy to %s: %w", networkName, err)
	}
	return nil
}

// checkStarted fails if a decrypting proxy exits before it logs its ready line, e.g. on a CA, credentials or path rules
// it can't load; only those add a startup step that fails on bad input, so other runs skip the check. One still running
// at proxyReadyTimeout passes, as its logs may be unreadable (log driver none).
func (h proxyHandle) checkStarted() error {
	if !h.decrypts() {
		return nil
	}

	deadline := time.Now().Add(h.client.timing.proxyReadyTimeout)
	for !h.loggedReady() {
		if err := h.checkRunning(); err != nil {
			return err
		}
		if !time.Now().Before(deadline) {
			return nil
		}
		time.Sleep(h.client.timing.proxyPollInterval)
	}
	return nil
}

// loggedReady reports whether the proxy logged that it is listening.
func (h proxyHandle) loggedReady() bool {
	logs, err := h.client.logs(h.container)
	return err == nil && proxy.LoggedReady(logs)
}

// checkRunning fails with the proxy's last log lines when it is no longer running.
func (h proxyHandle) checkRunning() error {
	out, err := h.client.run("inspect", arg("format", "{{.State.Running}}"), h.container)
	if err == nil && strings.TrimSpace(out) == "true" {
		return nil
	}
	logs, _ := h.client.logs(arg("tail", "20"), h.container)
	return fmt.Errorf("proxy exited on start:\n%s", strings.TrimSpace(logs))
}

// proxyRules returns rules as the proxy's allow rules, validated so a bad one fails before the proxy starts.
func proxyRules(rules []sandbox.AllowRule) ([]proxy.Rule, error) {
	converted := make([]proxy.Rule, 0, len(rules))
	for _, rule := range rules {
		converted = append(converted, proxy.Rule{Host: rule.Host, Paths: rule.Paths})
	}

	if err := proxy.ValidateRules(converted); err != nil {
		return nil, fmt.Errorf("proxy allow rules: %w", err)
	}
	return converted, nil
}

// sidecarEndpoint returns the run-network sidecar's endpoint, which takes no auth; a published proxy drops the env naming it.
func sidecarEndpoint() sandbox.ProxyEndpoint {
	return sandbox.ProxyEndpoint{
		Host: sidecars.ProxyHostAlias,
		Port: sidecars.ProxyPort,
	}
}

// proxyContainerName returns run id's proxy sidecar name.
func proxyContainerName(id sandbox.RunID) string {
	return sidecars.ProxyHostAlias + "-" + id.String()
}
