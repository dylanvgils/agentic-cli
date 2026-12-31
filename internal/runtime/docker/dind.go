package docker

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/image/sidecars"
	"github.com/dylanvgils/agentic-cli/internal/image/toolimage"
	"github.com/dylanvgils/agentic-cli/internal/infra/hostfs"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/runtime/dind"
	"github.com/dylanvgils/agentic-cli/internal/runtime/sandbox"
)

const (
	// dindPort is dockerd's TLS port.
	dindPort = "2376"

	// dindCertMountDir is the sidecar's DOCKER_TLS_CERTDIR.
	dindCertMountDir = "/certs"

	// dindClientCertPath is where the tool container sees its client cert.
	dindClientCertPath = "/run/secrets/docker"

	// dindEtcSubdir holds the generated /etc identity files.
	dindEtcSubdir = "etc"

	// dindConfigSubdir holds the tool's writable DOCKER_CONFIG, mounted at dindConfigPath.
	dindConfigSubdir = "config"
	dindConfigPath   = "/run/docker-config"

	// dindDataRoot is a subdir of the image's VOLUME that dockerd creates, so it owns it regardless of host uid.
	dindDataRoot = dind.Home + "/.local/share/docker/data"

	// dindProbeTimeout bounds each readiness probe in seconds, so a hung dockerd can't stall it.
	dindProbeTimeout = "10"

	// dryRunAddressPoolPlaceholder stands in for the address pool in dry-run output, as the run network isn't created.
	dryRunAddressPoolPlaceholder = "<pool outside the run network>"
)

// dindLogTailOnFail is how many sidecar log lines a failed readiness wait shows.
const dindLogTailOnFail = "30"

// dindCapabilities is the sidecar's bounding set; they only take effect inside rootlesskit's user namespace.
// A cap missing here can never be regained by dockerd or its containers, even inside a nested user namespace.
var dindCapabilities = []string{
	// rootlesskit: create the user/mount namespaces, mount procfs and overlayfs, pivot_root for runc
	"SYS_ADMIN",
	// rootlesskit/dockerd: set up the network namespace, tap device, bridge and iptables rules
	"NET_ADMIN",
	// newuidmap/newgidmap: write the subuid/subgid maps (SETFCAP is needed to map uid 0 since kernel 5.12)
	"SETUID", "SETGID", "SETFCAP",
	// image extraction: keep layer file owners, modes, setuid bits and device nodes
	"CHOWN", "DAC_OVERRIDE", "FOWNER", "FSETID", "MKNOD",
	// runc: chroot into and drop caps for inner containers, signal their processes
	"SYS_CHROOT", "SETPCAP", "KILL",
	// Docker's default container caps, so inner containers get the usual set
	"AUDIT_WRITE", "NET_BIND_SERVICE", "NET_RAW",
}

// dindSecurityOpts relax only what rootlesskit needs to create a user namespace and mount procfs.
// no-new-privileges is absent on purpose: it would block newuidmap/newgidmap's file capabilities.
var dindSecurityOpts = []string{
	"apparmor=unconfined",
	"systempaths=unconfined",
}

// dindDevices are the only host devices exposed; slirp4netns needs tun.
var dindDevices = []string{"/dev/net/tun"}

// dindHandle identifies the per-run sidecar and its run dir.
type dindHandle struct {
	client    *Client
	id        sandbox.RunID
	identity  dind.Identity
	container string
	runDir    string
	// addressPool is dockerd's --default-address-pool
	addressPool string
}

// newDindHandle derives the per-run resource names without creating anything, so it is safe for dry runs.
func (c *Client) newDindHandle(rs toolRun) (dindHandle, error) {
	if rs.User == nil {
		return dindHandle{}, errNoHostUser
	}
	identity, err := dind.NewIdentity(*rs.User)
	if err != nil {
		return dindHandle{}, err
	}

	return dindHandle{
		client:      c,
		id:          rs.RunID,
		identity:    identity,
		container:   dindContainerName(rs.RunID),
		runDir:      dindRunDir(rs.ToolHome, rs.RunID),
		addressPool: dryRunAddressPoolPlaceholder,
	}, nil
}

// runArgs builds the `docker run` arguments for the rootless dockerd sidecar, on rs's run network so with the proxy
// its egress is confined too.
func (h dindHandle) runArgs(rs toolRun) []string {
	args := []string{
		// No --rm, so a crashed sidecar keeps its logs for waitReady
		"run",
		"--detach",
		// Reaps the shims inner containers leave behind, as rootlesskit doesn't
		"--init",
		readOnlyFlag,
		pullNeverFlag,
		arg("name", h.container),
		arg("network", rs.network),
		arg("network-alias", dindHostAlias),
		label(sandbox.LabelProject, sandbox.LabelProjectVal),
		arg("pids-limit", rs.Dind.Limits.PidsLimit),
		arg("cpus", rs.Dind.Limits.CPUs),
		arg("memory", rs.Dind.Limits.Memory),
		// Same user as the tool, so writes to /workspace land as the host user
		arg("user", h.identity.UserGroup()),
		sandbox.EnvArg("HOME", dind.Home),
		arg("cap-drop", "ALL"),
	}
	args = append(args, ownerLabels(rs.container, rs.RunID)...)
	args = append(args, h.securityArgs()...)
	args = append(args, h.daemonDirArgs()...)
	args = append(args, h.identityMountArgs()...)
	for _, m := range workspaceMounts(rs.RunSpec) {
		spec := volumeSpec(m)
		args = append(args, arg("volume", spec))
	}

	if rs.ProxyEnabled() {
		args = append(args, proxyEnvArgs(false)...)
	}

	// dockerd calls registries itself, also ones the proxy decrypts; only the cert, never the key
	if m, ok := proxyCAMount(rs.RunSpec); ok {
		args = append(args, arg("volume", volumeSpec(m)))
	}

	// Trailing flags are passed through to dockerd
	return append(args,
		sidecars.DindImage,
		arg("data-root", dindDataRoot),
		arg("default-address-pool", h.addressPool),
	)
}

// securityArgs returns the sidecar's added capabilities, seccomp profile, security options and devices.
func (h dindHandle) securityArgs() []string {
	seccompProfile := filepath.Join(h.runDir, dind.SeccompFileName)
	args := sandbox.RepeatArg("cap-add", dindCapabilities)
	args = append(args, arg("security-opt", "seccomp="+seccompProfile))
	args = append(args, sandbox.RepeatArg("security-opt", dindSecurityOpts)...)
	return append(args, sandbox.RepeatArg("device", dindDevices)...)
}

// daemonDirArgs returns dockerd's runtime and scratch dirs and its TLS cert mounts.
func (h dindHandle) daemonDirArgs() []string {
	serverCerts := h.certVolume(dind.ServerCertSubdir, dindCertMountDir+"/"+dind.ServerCertSubdir)
	// Client cert for waitReady's probe
	clientCerts := h.certVolume(dind.ClientCertSubdir, dindCertMountDir+"/"+dind.ClientCertSubdir)
	return []string{
		arg("tmpfs", "/run:rw,mode=1777"),
		arg("tmpfs", "/tmp:rw,mode=1777"),
		sandbox.EnvArg("DOCKER_TLS_CERTDIR", dindCertMountDir),
		arg("volume", serverCerts),
		arg("volume", clientCerts),
	}
}

// identityMountArgs returns the read-only mounts of the sidecar's /etc identity files.
func (h dindHandle) identityMountArgs() []string {
	var args []string
	for _, name := range dind.IdentityFiles {
		spec := volumeSpec(sandbox.Mount{
			Source:   filepath.Join(h.runDir, dindEtcSubdir, name),
			Target:   "/etc/" + name,
			ReadOnly: true,
		})
		args = append(args, arg("volume", spec))
	}
	return args
}

// toolArgs returns the env and mounts pointing the tool's docker CLI at the sidecar.
func (h dindHandle) toolArgs() []string {
	configDir := volumeSpec(sandbox.Mount{
		Source: filepath.Join(h.runDir, dindConfigSubdir),
		Target: dindConfigPath,
	})
	return []string{
		sandbox.EnvArg(sandbox.DockerHostEnv, "tcp://"+dindHostAlias+":"+dindPort),
		sandbox.EnvArg(sandbox.DockerTLSVerifyEnv, "1"),
		sandbox.EnvArg(sandbox.DockerCertPathEnv, dindClientCertPath),
		sandbox.EnvArg(sandbox.DockerConfigEnv, dindConfigPath),
		arg("volume", h.certVolume(dind.ClientCertSubdir, dindClientCertPath)),
		arg("volume", configDir),
	}
}

// certVolume returns a read-only bind of one per-run cert subdir.
func (h dindHandle) certVolume(subdir, containerPath string) string {
	return volumeSpec(sandbox.Mount{
		Source:   filepath.Join(h.runDir, subdir),
		Target:   containerPath,
		ReadOnly: true,
	})
}

// waitReady polls dockerd until it answers, the sidecar exits, the timeout passes or interrupt fires.
func (h dindHandle) waitReady(interrupt <-chan os.Signal) error {
	clientCerts := dindCertMountDir + "/" + dind.ClientCertSubdir
	probe := []string{
		"exec",
		sandbox.EnvArg(sandbox.DockerHostEnv, "tcp://localhost:"+dindPort),
		sandbox.EnvArg(sandbox.DockerTLSVerifyEnv, "1"),
		sandbox.EnvArg(sandbox.DockerCertPathEnv, clientCerts),
		h.container,
		"timeout", dindProbeTimeout,
		"docker", "version", arg("format", "{{.Server.Version}}"),
	}

	timing := h.client.timing
	start := time.Now()
	lastProgress := start
	reason := fmt.Sprintf("did not become ready within %s", timing.dindReadyTimeout)
	for {
		if _, err := h.client.run(probe...); err == nil {
			return nil
		}

		if h.exited() {
			reason = "exited before becoming ready"
			break
		}
		if time.Since(start) > timing.dindReadyTimeout {
			break
		}

		if time.Since(lastProgress) >= timing.dindProgressInterval {
			logging.Infof("still waiting for docker sidecar (%s)...", time.Since(start).Round(time.Second))
			lastProgress = time.Now()
		}

		select {
		case <-interrupt:
			return fmt.Errorf("docker sidecar startup interrupted")
		case <-time.After(timing.dindPollInterval):
		}
	}

	logs, _ := h.client.logs(arg("tail", dindLogTailOnFail), h.container)
	return fmt.Errorf("docker sidecar %s:\n%s", reason, strings.TrimSpace(logs))
}

// exited reports whether the sidecar has stopped or vanished.
func (h dindHandle) exited() bool {
	out, err := h.client.run("inspect", arg("format", "{{.State.Running}}"), h.container)
	return err != nil || strings.TrimSpace(out) == "false"
}

// startDind writes the run files, starts the sidecar and waits for dockerd.
func (c *Client) startDind(
	rs toolRun,
	logins []sandbox.RegistryLogin,
	interrupt <-chan os.Signal,
) (dindHandle, error) {
	logging.Info("starting docker sidecar...")
	h, err := c.newDindHandle(rs)
	if err != nil {
		return dindHandle{}, err
	}

	if h.addressPool, err = c.dindAddressPool(rs.network); err != nil {
		return dindHandle{}, err
	}

	clientConfig := dindClientConfig(rs.RunSpec, logins)
	if err := h.writeRunFiles(clientConfig); err != nil {
		return dindHandle{}, err
	}

	args := h.runArgs(rs)
	if _, err := c.run(args...); err != nil {
		return dindHandle{}, fmt.Errorf("start docker sidecar: %w", err)
	}

	if err := h.waitReady(interrupt); err != nil {
		return dindHandle{}, err
	}

	return h, nil
}

// writeRunFiles writes the certs and config files the run mounts.
func (h dindHandle) writeRunFiles(clientConfig sandbox.DockerConfig) error {
	if err := hostfs.Private.MkdirAll(h.runDir); err != nil {
		return fmt.Errorf("create dind run dir: %w", err)
	}

	if err := dind.WriteCerts(h.runDir, []string{dindHostAlias, "localhost", "127.0.0.1", "::1"}); err != nil {
		return err
	}

	configDir := filepath.Join(h.runDir, dindConfigSubdir)
	if err := writeDindClientConfig(configDir, clientConfig); err != nil {
		return err
	}

	seccompProfile := filepath.Join(h.runDir, dind.SeccompFileName)
	if err := dind.WriteSeccompProfile(seccompProfile); err != nil {
		return err
	}

	etcDir := filepath.Join(h.runDir, dindEtcSubdir)
	return dind.WriteIdentityFiles(etcDir, h.identity)
}

// dindAddressPool returns an address pool for inner networks that overlaps none of network's subnets.
func (c *Client) dindAddressPool(network string) (string, error) {
	subnets, err := c.networkSubnets(network)
	if err != nil {
		return "", err
	}
	return dind.AddressPool(subnets)
}

// dryRunDind prints the sidecar command and returns the tool args without provisioning anything.
func (c *Client) dryRunDind(rs toolRun) (toolArgs []string, err error) {
	handle, err := c.newDindHandle(rs)
	if err != nil {
		return nil, err
	}

	sandbox.PrintDryRun("docker sidecar", "docker", handle.runArgs(rs))
	return handle.toolArgs(), nil
}

// workspaceMounts returns the tool's /workspace mounts, so the sidecar sees the same paths and :ro overlays.
func workspaceMounts(rs sandbox.RunSpec) []sandbox.Mount {
	var result []sandbox.Mount
	for _, m := range rs.Mounts {
		if m.Target == sandbox.WorkspaceContainerPath || strings.HasPrefix(m.Target, sandbox.WorkspaceContainerPath+"/") {
			result = append(result, m)
		}
	}
	return result
}

// proxyCAMount returns rs's CA bundle mount; false when the proxy doesn't decrypt.
func proxyCAMount(rs sandbox.RunSpec) (sandbox.Mount, bool) {
	if rs.Egress.CA == nil {
		return sandbox.Mount{}, false
	}

	isBundle := func(m sandbox.Mount) bool { return m.Target == toolimage.SystemCABundlePath }
	i := slices.IndexFunc(rs.Mounts, isBundle)
	if i < 0 {
		return sandbox.Mount{}, false
	}

	return rs.Mounts[i], true
}

// dindClientConfig returns the tool's docker client config.
func dindClientConfig(rs sandbox.RunSpec, logins []sandbox.RegistryLogin) sandbox.DockerConfig {
	config := sandbox.DockerConfig{Logins: logins}
	if rs.ProxyEnabled() {
		config.ProxyURL = proxyURL
		config.NoProxy = loopbackNoProxy
	}

	return config
}

// writeDindClientConfig writes config to the tool's DOCKER_CONFIG dir.
func writeDindClientConfig(dir string, config sandbox.DockerConfig) error {
	if err := hostfs.Private.MkdirAll(dir); err != nil {
		return fmt.Errorf("create docker config dir: %w", err)
	}

	if config.Empty() {
		return nil
	}

	content, err := config.JSON()
	if err != nil {
		return err
	}

	if err := hostfs.Private.WriteFile(filepath.Join(dir, "config.json"), content); err != nil {
		return fmt.Errorf("write docker config: %w", err)
	}

	return nil
}

// dindContainerName returns run id's dind sidecar name.
func dindContainerName(id sandbox.RunID) string {
	return dindHostAlias + "-" + id.String()
}

// dindRunDir returns run id's host dir under toolHome.
func dindRunDir(toolHome string, id sandbox.RunID) string {
	return filepath.Join(toolHome, dindDirName, id.String())
}
