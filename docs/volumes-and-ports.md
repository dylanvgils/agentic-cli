# Volumes, ports and env vars

Give a run extra mounts, ports and env vars. Each flag has a matching `[run]` key in [`.agenticrc.toml`](config.md#run). For the mounts agentic adds itself, see [Volume mounts](volume-mounts.md).

## Volumes

`--volume` takes a bind mount (`host/path:container/path`) or a named volume (`name:container/path`). Named volumes are created on first use and persist across runs. Paths support [placeholders](config.md#mount-variable-expansion).

```bash
agentic run -v 'maven:$CONTAINER_HOME/.m2' claude    # named volume, read-write
agentic run -v '~/notes:/notes' claude               # bind mount, read-only
agentic run -v '~/.m2:$CONTAINER_HOME/.m2:rw' claude # bind mount, writable
```

- Bind mounts are **read-only unless you add `:rw`**. Other Docker options can follow it (`:rw,z`).
- Named volumes are writable unless you add `:ro`.
- `/workspace` and the tool's own state directories are always writable.

To keep part of the workspace read-only, mount it over itself:

```bash
agentic run -v '$PWD/.git:/workspace/.git' claude
```

Manage volumes with `agentic volume`:

```bash
agentic volume create maven
agentic volume list               # alias: ls, or agentic volumes
agentic volume remove maven       # alias: rm
agentic volume remove --all       # every agentic volume; asks first, --yes skips the question
```

With the microsandbox runtime, msb stores the volume as `agentic-<name>`. `list` and `remove` cover these too; `create` is Docker-only.

## Sandbox-only directories

A `node_modules` installed on a Mac has binaries that fail in the Linux sandbox. `sandbox_dirs` gives the sandbox its own copy of such directories:

```toml
# .agenticrc.toml
[run]
sandbox_dirs = ["node_modules", "packages/*/node_modules"]
```

- The copy starts empty and persists across runs.
- Entries are relative to `$PWD`. Parent directories can be globs, which skip hidden directories and `node_modules`; `**` isn't supported.
- An entry is skipped without its parent directory, and `node_modules` without a `package.json` next to it.
- Symlinks, files and directories overlapping another mount are refused; globs skip them with a warning.
- Matching happens when the run starts, so a package added later is covered from the next run.
- Don't run `rm -rf node_modules` on your machine during a run: the sandbox then uses your `node_modules` instead of its own. If you did, restart the run.

Each copy is a named volume, such as `myapp-node_modules-<hash>`. After deleting a project, find it with `agentic volume list` and remove it with `agentic volume remove <name>`.

On microsandbox, `sandbox_dirs_storage = "disk"` is faster with many small files. Each copy is then a new disk of up to 20G, for one run at a time.

## Forwarding ports

`--port` forwards a port on your machine to the tool, for example to open a dev server the agent started. It takes `PORT` or `HOST:GUEST`, optionally with `/tcp`, and can be repeated.

```bash
agentic run --no-proxy --port 3000 claude                # localhost:3000 -> 3000 in the tool
agentic run --runtime microsandbox --port 8080:5173 claude
```

- TCP only, bound to `127.0.0.1`.
- The server in the tool must listen on `0.0.0.0`, not `localhost`. For Vite, that's `vite --host`.
- Pages you open from a forwarded port run in your browser. See [Leftover risk](security-model.md#leftover-risk).
- A run refuses a host port that's already in use, and Docker refuses ports on a remote [Docker context](commands.md#global-flags).
- Docker can't forward ports with the [egress proxy](egress-proxy.md) on. Use the [microsandbox runtime](microsandbox.md), or turn the proxy [off](egress-proxy.md#turning-it-off), which opens the network and doesn't work with [injected credentials](credential-injection.md).
- On Docker, ports that [`--dind`](docker-in-docker.md) containers publish stay inside the run. To open one, the agent relays a forwarded port to it; the [environment instructions](environment-instructions.md) tell it how.
- `agentic ps` lists each run's forwarded ports.

## Environment variables

`-e`/`--env` sets `KEY=VALUE`, or forwards the host value with a bare `KEY` (skipped if unset):

```bash
agentic run -e NODE_OPTIONS=--max-old-space-size=4096 claude
agentic run -e CI claude
```

- Values are visible inside the sandbox and, for a container, in `docker inspect`. Use [credential injection](credential-injection.md) for API keys.
- `TZ` and the terminal vars (`COLORTERM`, `TERM`, `TERM_PROGRAM`, `TERM_PROGRAM_VERSION`, `NO_COLOR`, `FORCE_COLOR`) are forwarded from the host automatically. Override them like any other var (`-e TZ=UTC`).

Names agentic manages are refused:

| Names                                                                                                                                                                              | Reserved                                                                                             |
| ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------- |
| `TOOL_HOME`, `CONTAINER_HOME`, `AGENTIC_MARKETPLACES`, `AGENTIC_MARKETPLACE_PLUGINS`, `AGENTIC_PROXY_CA`, `AGENTIC_DOCKER_CONFIG`, `AGENTIC_SKIP_ENTRYPOINT`, `AGENTIC_REGISTRY_*` | Always                                                                                               |
| `HTTP_PROXY`, `HTTPS_PROXY`, `NODE_USE_ENV_PROXY` and the other proxy vars                                                                                                         | With the [egress proxy](egress-proxy.md) on                                                          |
| `DOCKER_HOST`, `DOCKER_TLS_VERIFY`, `DOCKER_CERT_PATH`, `DOCKER_CONFIG`, `DOCKER_CONTEXT`                                                                                          | With [`--dind`](docker-in-docker.md)                                                                 |
| `AGENTIC_MAVEN_PROXY_*`, `GRADLE_OPTS`                                                                                                                                             | With the `maven` and `gradle` [proxy integrations](egress-proxy.md#tools-that-ignore-proxy-env-vars) |
| The [CA trust vars](credential-injection.md#how-it-works)                                                                                                                          | With credential injection or [path rules](egress-proxy.md#path-rules)                                |
| Each credential entry's `env` names                                                                                                                                                | With [credential injection](credential-injection.md#how-it-works)                                    |
| `GH_HOST`                                                                                                                                                                          | With a credential [`host`](config.md#runproxycredentials)                                            |
