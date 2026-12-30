# Docker-in-Docker

`--dind` gives a tool its own rootless Docker daemon in a per-run sidecar, never the host's socket, which would give the agent root on your machine. Use it when the agent needs to build images, run containers, use `docker compose` or test devcontainers. With the microsandbox runtime, the daemon runs [inside the VM](microsandbox.md#docker-in-the-vm) instead.

## Usage

The Docker host must allow unprivileged user namespaces, the default on Docker Desktop and most Linux distributions.

```bash
agentic build claude --base docker   # once: add the Docker CLI layer
agentic run --dind claude
```

Or per project, with [`[run.dind]`](config.md#rundind):

```toml
[run.dind]
enabled = true
memory = "8g" # sidecar only
```

Inner containers' published ports are reachable from the tool at `agentic-docker:<port>`. To open one on your machine, [forward a port](volumes-and-ports.md#forwarding-ports).

With `--proxy`, pulls, builds and containers go through the allowlist. Docker Hub is allowed automatically; allow other registries yourself, e.g. `allowed_hosts = ["ghcr.io"]`.

### Private registries

The `docker-registry` [preset](credential-injection.md#presets) logs `docker` in without giving the agent the secret, and allows the registry's host:

```toml
[[run.proxy.credentials]]
preset = "docker-registry"
host = "harbor.example.com"
username = "robot$agentic"
secret = "store:harbor"
```

- Add an entry per registry.
- The login is pull-only, except in [monitor mode](egress-proxy.md#monitor-mode): the proxy answers everything but `GET` and `HEAD` with a 405. `push = true` on the entry lets the agent do whatever the account can, deleting included.
- Prefer an account that can only pull what the agent needs. The agent can read whatever the account can, and the registry's [tokens](credential-injection.md#limitations) hold its push rights, also outside the sandbox.
- With microsandbox, a pull-only login needs [`backend = "agentic"`](egress-proxy.md#with-microsandbox).
- If a pull is blocked on another host, such as the registry's storage, add it to `allowed_hosts`.

See the [Harbor recipe](recipes.md#private-harbor-registry) and the [unsupported registries](credential-injection.md#limitations).

## How it stays isolated

- **Tool container**: keeps all its [restrictions](security-model.md#layers), and only gains a client cert and the [reserved](volumes-and-ports.md#environment-variables) `DOCKER_*` env vars.
- **Rootless daemon**: runs as your user in a user namespace, never `--privileged`. Running agentic as root with `--dind` is refused.
- **Id mapping**: files inner containers write to `/workspace` as root are owned by you. Other inner ids map to a range from 2,000,000,000 that no host account owns.
- **Sidecar privileges**: only the sidecar gets namespace-scoped capabilities, unconfined AppArmor, an unmasked `/proc` and `/dev/net/tun`, and runs without `no-new-privileges`. It needs these to create the user namespace.
- **Seccomp**: Docker's default profile, minus kernel interfaces nested containers don't need (`bpf`, `perf_event_open`, `syslog`, ...). Keyring syscalls stay blocked.
- **Image**: `agentic-dind`, built locally from `docker:<version>-dind-rootless` without setuid/setgid bits. A `--dind` run rebuilds it with a fresh pull once it's over a week old; if that fails, the run warns and uses the old one.
- **Mutual TLS**: per-run throwaway certs; the CA key never touches disk. Inner containers can't drive the daemon unless they mount its socket or certs.
- **Filesystem**: the daemon sees only `/workspace`, and read-only mounts under it stay read-only.
- **Cleanup**: images, containers, volumes, certs and Docker config (including `docker login` credentials) are removed when the run ends, also after a [crash](security-model.md#leftover-risk).

## Limitations

- Inner containers get namespace-scoped `CAP_SYS_ADMIN`/`CAP_NET_ADMIN`, which exposes kernel interfaces (nf_tables, mounts, nested user namespaces) a plain container can't reach. Keep the host kernel patched.
- The agent can push to a registry in `allowed_hosts` that it has a login for. Only a [`docker-registry`](#private-registries) login is pull-only, and only through its own `host`.
- The sidecar's limits default to the tool's, so a run can use up to twice them. Images and volumes use the Docker host's disk with no size limit.
- An inner container can read the sidecar's own files, including its TLS key.
- Inner networks use `/24` subnets from `10.200.0.0/16` (or `10.201`/`10.202` when the run network overlaps), so inner containers can't reach hosts in that range.
- The [`docker-registry`](#private-registries) preset with `push = true` fails if the registry's token service answers an OAuth `POST` with 403.
- [Proxy-injected credentials](credential-injection.md#limitations) don't work in inner containers.
