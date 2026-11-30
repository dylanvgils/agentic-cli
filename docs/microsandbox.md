# Microsandbox runtime

By default each tool runs in a Docker container, which shares the host's kernel. The microsandbox runtime runs it in a [microsandbox](https://docs.microsandbox.dev) (`msb`) microVM instead, with its own kernel, so a kernel exploit inside it doesn't reach your machine. Images are still built with Docker and loaded into msb.

## Requirements

- Docker, to build the images.
- msb 0.7.12 or newer on your `PATH`. Older versions are refused.
- Hardware virtualization: KVM on Linux, Hypervisor.framework on macOS.
- On WSL 2, nested virtualization, so KVM works inside it. See [WSL 2](#wsl-2).

### WSL 2

Nested virtualization needs Windows 11.

1. Add this to `%UserProfile%\.wslconfig`:

   ```ini
   [wsl2]
   nestedVirtualization=true
   ```

2. Restart WSL: `wsl --shutdown`.
3. Check that `/dev/kvm` exists inside WSL.

## Usage

```bash
agentic run --runtime microsandbox claude
```

Or set it per project, so every run there uses it:

```toml
[run]
runtime = "microsandbox"
```

`--runtime docker` overrides the config for one run. Changing `runtime` in a config file needs your [approval](config.md#setting-approval) on the next run, like other keys that change how far the tool reaches.

The first run of an image copies it from Docker into msb, which takes a while. Later runs reuse the copy until you rebuild or update the image, and then older copies are removed. `agentic clean` removes the msb copies as well.

## What's different from Docker

- **Filesystem**: the VM's root is writable but discarded when it exits, so there's no read-only root and no separate temp dirs. The workspace, tool home and `--volume` mounts work as with Docker.
- **Docker-in-Docker**: the daemon runs inside the VM, not in a sidecar. See [Docker in the VM](#docker-in-the-vm).
- **Private networks**: without the proxy, the VM can't reach your LAN or the host.
- **Egress allowlist**: msb's own network policy enforces it, with no access log and no `--proxy-monitor`, unless you pick agentic-proxy. See [With microsandbox](egress-proxy.md#with-microsandbox).
- **Credential injection**: msb swaps [`[[run.proxy.credentials]]`](credential-injection.md) secrets in for its own placeholder, without the proxy, unless agentic-proxy injects them.
- **Named volumes**: msb stores them as `agentic-<name>`. See [Named volumes](volumes-and-ports.md#volumes).
- **Limits**: `cpus` (rounded up to a whole number) and `memory` apply to the VM. `pids_limit` is ignored.

## Docker in the VM

```bash
agentic run --runtime microsandbox --dind claude
```

`--dind` and `[run.dind] enabled` start a Docker daemon inside the tool's own VM. No `--base docker` is needed: the first such run builds `<image>-dockerd`, the tool image plus Docker's daemon and CLI, and copies that into msb instead. It's rebuilt after the tool image changes, and `agentic clean` removes it with the tool image.

- **Root in the VM**: dockerd runs as root, so the tool can reach root in the VM through it. The VM stays the boundary: msb enforces the allowlist, read-only mounts and credentials from the host side.
- **Storage**: images, containers and volumes live on a private 20G disk that's deleted when the VM exits.
- **Limits**: the daemon shares the VM's `cpus` and `memory`. `[run.dind]` limits and `--dind-*` flags are ignored with a warning.
- **Ports**: published ports are on `localhost` in the VM, not on your machine.
- **With the allowlist**: msb inspects HTTPS with its own CA, which inner containers don't trust. See [HTTPS in inner containers](#https-in-inner-containers).

### HTTPS in inner containers

With `--proxy`, give a container the VM's CA bundle:

```bash
docker run -v /etc/ssl/certs/ca-certificates.crt:/etc/ssl/certs/ca-certificates.crt:ro <image>
```

For `docker build` steps that fetch over HTTPS:

1. Copy the bundle into the build context: `cp /etc/ssl/certs/ca-certificates.crt .`
2. Add it in the Dockerfile before those steps:

   ```dockerfile
   COPY ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
   ```

## Limitations

- msb writes the terminal output of each run to its `exec.log`, so a secret printed to the terminal ends up on disk.
- A VM escape lands in msb's process on the host, which runs as your user. See [Security model](security-model.md).
- `agentic prune` doesn't sweep VMs: only the run's watchdog stops the VM of a killed run. If the watchdog was killed too:
  1. Find the VM's name with `agentic ps --all`.
  2. Stop it with `msb stop <name>`.
