# Microsandbox runtime

The microsandbox runtime runs a tool in a [microsandbox](https://docs.microsandbox.dev) (`msb`) microVM with its own kernel, instead of a container on the host's kernel. Use it when you want a kernel exploit inside the sandbox not to reach your machine. Images are still built with Docker and copied into msb.

## Requirements

- Docker, to build the images.
- msb 0.7.12 or newer on your `PATH`.
- Hardware virtualization: KVM on Linux, Hypervisor.framework on macOS.
- On WSL 2 (Windows 11), nested virtualization:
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

Or per project, overridden for one run with `--runtime docker`:

```toml
[run]
runtime = "microsandbox"
```

The first run of an image copies it into msb, which takes a while. Later runs reuse the copy until the image is rebuilt. `agentic clean` removes the copies too.

## What's different from Docker

- **Filesystem**: the VM's root is writable but discarded on exit. The workspace, tool home and `--volume` mounts work as with Docker, but `chown` on them always fails, even as root.
- **Network**: without the proxy, the VM can't reach your LAN or the host. The [allowlist](egress-proxy.md#with-microsandbox) is enforced by msb unless you pick agentic-proxy, and msb injects [credentials](credential-injection.md) itself.
- **Ports**: [forwarded](volumes-and-ports.md#forwarding-ports) with `--proxy` too.
- **Named volumes**: stored as `agentic-<name>`. See [Volumes](volumes-and-ports.md#volumes).
- **Limits**: `cpus` (rounded up to a whole number) and `memory` apply to the VM. `pids_limit` is ignored.

## Docker in the VM

```bash
agentic run --runtime microsandbox --dind claude
```

`--dind` starts a Docker daemon inside the tool's VM. It needs no `--base docker`: the first such run builds `<image>-dockerd`, the tool image plus Docker, and uses that instead. It's rebuilt after the tool image changes and removed with it.

- **Root in the VM**: dockerd runs as root, so the tool can reach root in the VM. The VM stays the boundary: msb enforces the allowlist, read-only mounts and credentials from the host side.
- **Storage**: images, containers and volumes live on a private 20G disk, deleted when the VM exits.
- **Limits**: the daemon shares the VM's `cpus` and `memory`; `[run.dind]` limits are ignored.
- **Ports**: published ports are on `localhost` in the VM, not on your machine.

### HTTPS in inner containers

With `--proxy`, msb inspects HTTPS with its own CA, which inner containers don't trust. Give a container the VM's CA bundle:

```bash
docker run -v /etc/ssl/certs/ca-certificates.crt:/etc/ssl/certs/ca-certificates.crt:ro <image>
```

For `docker build` steps that fetch over HTTPS:

1. Copy the bundle into the build context: `cp /etc/ssl/certs/ca-certificates.crt .`
2. Add it in the Dockerfile before those steps:

   ```dockerfile
   COPY ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
   ```

## Files from earlier versions

Files created by earlier versions can lose their executable bit in the VM. On Linux, their symlinks become text files.

1. List them:

   ```bash
   # Linux, needs the attr package
   getfattr --recursive --physical --name=user.msb.override_stat --encoding=hex . 2>/dev/null \
     | grep --before-context=1 --extended-regexp '(ed81|c081|ffa1)0000.{8}$'

   # macOS, also lists unaffected files
   xattr -r . | grep user.msb.override_stat
   ```

2. Reinstall `node_modules` and tool plugins. For other files, run `chmod +x` or recreate the symlink.

## Limitations

- msb writes each run's terminal output to its `exec.log`, so a secret printed to the terminal ends up on disk.
- A VM escape lands in msb's process on the host, which runs as your user.
- `agentic prune` doesn't stop VMs. If agentic and its watchdog were both killed, find the VM with `agentic ps --all` and stop it with `msb stop <name>`.
