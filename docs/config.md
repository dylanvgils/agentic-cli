# Configuration

Agentic reads settings from three places:

- `agentic.json` holds machine-wide settings. Trust and approvals live next to it in [`state.json`](#statejson).
- `.agenticrc.toml` files hold per-directory settings, and `.agentic/tools` dirs beside them hold [your own tools](tools.md#your-own-tool).
- CLI flags hold per-run settings.

For a scalar setting, the most specific value wins. Most list settings add up across files and flags (see [Precedence](#precedence)).

Run `agentic config` to see the merged result for the current directory and which file set each value, or `agentic config --format toml` to [export it](#merge-semantics).

Set the [data directory](disk-space.md#data-directory) with `AGENTIC_HOME` or `--home`, not in a config file.

## `agentic.json`

Stored at `$AGENTIC_HOME/agentic.json`. Agentic creates it when missing and never changes your settings; edit it with any text editor. An unknown key is an error.

| Key                  | Type   | Description                                                                                                                | CLI flag           |
| -------------------- | ------ | -------------------------------------------------------------------------------------------------------------------------- | ------------------ |
| `registry`           | scalar | Registry prefix for base image pulls. See [Registry proxy](images.md#registry-proxy).                                      | `--registry`       |
| `docker_context`     | scalar | Machine-wide default Docker context. See [Precedence](#precedence).                                                        | `--docker-context` |
| `log_retention_days` | scalar | Days to keep [log dirs](disk-space.md#data-directory). Default: `3`.                                                       | -                  |
| `apt_refresh_days`   | scalar | Days between [reinstalls](images.md#versions-and-updates) of the apt packages. Default: `7`.                               | -                  |
| `allowed_tools`      | list   | Tools you can build and run on this machine; projects can only narrow it, and `update --all` skips the rest. Default: all. | -                  |
| `blocked_workspaces` | list   | Directories agentic [refuses to run in](volume-mounts.md#mount-safety), next to the built-in ones. Default: none.          | -                  |
| `marketplaces`       | list   | [Marketplaces](#marketplaces) to [use in every project](marketplaces.md#use-in-every-project).                             | -                  |

## `state.json`

Agentic records what it learns at `$AGENTIC_HOME/state.json`, apart from your settings. Delete an entry to revoke it, or the whole file to reset all trust and approvals.

| Key                       | Description                                                                               |
| ------------------------- | ----------------------------------------------------------------------------------------- |
| `trusted_dirs`            | Directories you trusted, by prompt or `--trust-dir`, stored as real paths                 |
| `setting_approvals`       | Your [setting approvals](#setting-approval) per dir with a config or tool files           |
| `last_update_check`       | When agentic last checked for a new release                                               |
| `last_tool_version_check` | When agentic last checked each tool for an update                                         |
| `last_base_check`         | When agentic last found each image on the current base image                              |

## `.agenticrc.toml`

A `.agenticrc.toml` applies to its directory and all subdirectories. `agentic` walks up from `$PWD` and [combines](#merge-semantics) every file and `.agentic/tools` dir it finds. The walk stops at a file with `root = true`, or at the filesystem root.

```toml
# .agenticrc.toml
root = true

[build]
bases = ["java", "node"]
apt_packages = ["make", "gcc", "ripgrep"]

[build.versions]
java = "17"
node = "22"

[run]
mounts = ["maven:$CONTAINER_HOME/.m2"]
env = ["NODE_OPTIONS=--max-old-space-size=4096"]
pids_limit = "2048"
```

### Top-level keys

| Key              | Type   | Description                                                                                                                                 | Default   |
| ---------------- | ------ | ------------------------------------------------------------------------------------------------------------------------------------------- | --------- |
| `root`           | bool   | Stop the upward directory walk at this file                                                                                                 | -         |
| `namespace`      | string | Image namespace: lowercase letters and digits, separated by `.`, `_` or `-`. See [Per-project image set](recipes.md#per-project-image-set). | `agentic` |
| `docker_context` | string | [Docker context](commands.md#global-flags) to use for this project                                                                          | -         |

### `[build]`

Applied by `agentic build`. See [Images](images.md) for what each does.

| Key               | Type           | Description                                                                                                        | CLI flag                  |
| ----------------- | -------------- | ------------------------------------------------------------------------------------------------------------------ | ------------------------- |
| `bases`           | list           | Extra runtime layers (e.g. `["java", "dotnet"]`)                                                                   | `--base` / `--base-exact` |
| `apt_packages`    | list           | Extra Debian packages                                                                                              | `--apt` / `--apt-exact`   |
| `aqua_packages`   | list           | CLI tools from the aqua registry, as `<owner>/<name>@<version>`. See [updating](images.md#updating-aqua-packages). | -                         |
| `versions`        | table          | `[build.versions]` pins for `node`, `java`, `dotnet`, `go` or `docker`; a pin doesn't add the runtime              | `--<layer>`               |
| `custom_installs` | list of tables | Tools installed with shell commands. See below.                                                                    | -                         |

### `[[build.custom_installs]]`

Shell commands that install a tool. See [Extra packages and tools](images.md#extra-packages-and-tools).

| Key    | Type   | Description                                                                       |
| ------ | ------ | --------------------------------------------------------------------------------- |
| `name` | string | Identifier, must match `^[a-zA-Z0-9._-]+$` and be unique across all merged files. |
| `run`  | list   | Shell commands, run in order as root in one `RUN` layer per entry.                |

### `[run]`

Applied by `agentic run`.

| Key                    | Type   | Description                                                                                                                                           | CLI flag       | Default       |
| ---------------------- | ------ | ----------------------------------------------------------------------------------------------------------------------------------------------------- | -------------- | ------------- |
| `mounts`               | list   | Bind mounts or named volumes, with the same syntax as [`--volume`](volumes-and-ports.md#volumes)                                                      | `--volume`     | -             |
| `sandbox_dirs`         | list   | Workspace dirs the sandbox keeps its own copy of, e.g. `node_modules`. See [Sandbox-only directories](volumes-and-ports.md#sandbox-only-directories). | -              | -             |
| `sandbox_dirs_storage` | string | `"directory"`, or `"disk"` for [faster small files](volumes-and-ports.md#sandbox-only-directories) on microsandbox                                    | -              | `"directory"` |
| `env`                  | list   | `KEY=VALUE`, or bare `KEY` to forward the host value. See [Environment variables](volumes-and-ports.md#environment-variables).                        | `--env`        | -             |
| `ports`                | list   | `"PORT"` or `"HOST:GUEST"` to forward from `127.0.0.1`. See [Forwarding ports](volumes-and-ports.md#forwarding-ports).                                | `--port`       | -             |
| `allowed_tools`        | list   | Tools you can build and run in this directory tree. See [Merge semantics](#merge-semantics).                                                          | -              | all tools     |
| `runtime`              | string | `"docker"`, or `"microsandbox"` to run in a [microVM](microsandbox.md)                                                                                | `--runtime`    | `"docker"`    |
| `pids_limit`           | string | PID limit (ignored by microsandbox)                                                                                                                   | `--pids-limit` | `1024`        |
| `cpus`                 | string | CPU limit, of the container or the [VM](microsandbox.md#whats-different-from-docker)                                                                  | `--cpus`       | `4`           |
| `memory`               | string | Memory limit (e.g. `"8g"`), of the container or the VM                                                                                                | `--memory`     | `4g`          |
| `check_updates`        | bool   | Check for a newer tool version on run. See [Versions and updates](images.md#versions-and-updates).                                                    | -              | `true`        |

Mount paths support [placeholders](#mount-variable-expansion). Limits in files must be positive, as docker reads zero or below as no limit; only the flags can lift them. Docker runs lower `cpus` to the number Docker has.

### `[run.args]`

Extra args passed to a tool on every run, keyed by tool name. They go before the args you give after the tool name. A run with `--` ([a command](commands.md#running-a-command)) leaves them out.

```toml
[run.args]
claude = ["--verbose"]
```

### `[run.instructions]`

Controls the [environment instructions](environment-instructions.md) each run writes into the tool's global instructions file.

| Key       | Type   | Description                                | Default |
| --------- | ------ | ------------------------------------------ | ------- |
| `enabled` | bool   | Write the block                            | `true`  |
| `custom`  | string | Text appended after the generated sections | -       |

```toml
[run.instructions]
custom = """
Always run `go test ./...` before considering a task finished.
"""
```

### `[run.proxy]`

| Key             | Type   | Description                                                                                                                                                                          | CLI flag                 | Default     |
| --------------- | ------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ------------------------ | ----------- |
| `enabled`       | bool   | Route egress through the allowlist proxy                                                                                                                                             | `--proxy` / `--no-proxy` | `false`     |
| `mode`          | string | `"enforce"` blocks hosts not on the allowlist; `"monitor"` only logs them, and turns the proxy on unless `enabled = false`.                                                          | `--proxy-monitor`        | `"enforce"` |
| `backend`       | string | What enforces the allowlist on microsandbox: `"native"` msb rules or `"agentic"` agentic-proxy. See [With microsandbox](egress-proxy.md#with-microsandbox).                          | `--proxy-backend`        | `"native"`  |
| `allowed_hosts` | list   | Hosts added to the tool's baseline. Exact (`"api.github.com"`), or `.`/`*.` prefix for a domain and its subdomains (`".github.com"`).                                                | -                        | -           |
| `integrations`  | list   | Tools that ignore the proxy env vars, to route through the proxy: `"maven"` or `"gradle"`. See [Tools that ignore proxy env vars](egress-proxy.md#tools-that-ignore-proxy-env-vars). | `--proxy-integration`    | -           |

### `[[run.proxy.allowed_paths]]`

| Key     | Type   | Description                                                 |
| ------- | ------ | ----------------------------------------------------------- |
| `host`  | string | Required. Exact hostname or IP, no wildcards, port or path. |
| `paths` | list   | Required. Path patterns starting with `/`.                  |

See [Path rules](egress-proxy.md#path-rules) for the pattern syntax and what's refused.

### `[[run.proxy.credentials]]`

| Key        | Type   | Description                                                                                                                                                                                         |
| ---------- | ------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `preset`   | string | One of the [presets](credential-injection.md#presets). Can't be combined with `hosts` or `header`.                                                                                                  |
| `hosts`    | list   | Exact hostnames or IPs, no wildcards. Required without `preset`. A host may appear in only one entry per tool.                                                                                      |
| `header`   | string | Header the tool sends the placeholder in, e.g. `"Authorization"`. Required without `preset`. Hop-by-hop, `Host` and `Content-Length` are refused.                                                   |
| `host`     | string | Exact hostname: the registry for `docker-registry` (required), or a `ghe.com` tenant for `github` or `copilot`, once per tool.                                                                      |
| `username` | string | Registry user name, e.g. `"robot$agentic"`. Required with `docker-registry`, refused otherwise.                                                                                                     |
| `push`     | bool   | `true` lets the agent [push to and delete from](docker-in-docker.md#private-registries) the registry. Only with `docker-registry`; default `false`.                                                 |
| `env`      | list   | Tool env vars set to the placeholder. Required without `preset`; replaces a preset's own list, refused with `docker-registry`. A name may appear in only one entry per tool.                        |
| `secret`   | string | Required. Host file with the secret: an absolute path, or one starting with `~`/`$HOME`. One line, at most 64 KiB. Or `store:<name>` for a [stored secret](credential-injection.md#stored-secrets). |
| `tools`    | list   | Tools the entry goes to, replacing the [default](credential-injection.md#presets).                                                                                                                  |

See [Credential injection](credential-injection.md) for usage.

### `[run.dind]`

| Key          | Type   | Description                                                                                                                      | CLI flag               | Default      |
| ------------ | ------ | -------------------------------------------------------------------------------------------------------------------------------- | ---------------------- | ------------ |
| `enabled`    | bool   | Start a Docker daemon: a [sidecar](docker-in-docker.md) or [in the VM](microsandbox.md#docker-in-the-vm). Needs `--base docker`. | `--dind` / `--no-dind` | `false`      |
| `pids_limit` | string | Sidecar PID limit (Docker runtime only)                                                                                          | `--dind-pids-limit`    | tool's value |
| `cpus`       | string | Sidecar CPU limit (Docker runtime only)                                                                                          | `--dind-cpus`          | tool's value |
| `memory`     | string | Sidecar memory limit (e.g. `"8g"`, Docker runtime only)                                                                          | `--dind-memory`        | tool's value |

### `[[marketplaces]]`

Git plugin repos to share with tools. See [Marketplaces](marketplaces.md).

| Key       | Type   | Description                                                                                                                                   | Default               |
| --------- | ------ | --------------------------------------------------------------------------------------------------------------------------------------------- | --------------------- |
| `name`    | string | Local name, must match `^[a-zA-Z0-9._-]+$`. The mount path is `~/marketplaces/<name>`, so it must be unique per tool across all merged files. | -                     |
| `url`     | string | `https://`, `ssh://` or `user@host:path`. Local paths and other transports are refused.                                                       | -                     |
| `tools`   | list   | Tools to mount it into (`claude`, `copilot`)                                                                                                  | every supporting tool |
| `plugins` | list   | Plugins to [install and enable](marketplaces.md#install-plugins) on every start                                                               | -                     |

```toml
[[marketplaces]]
name = "acme-plugins"
url  = "https://github.com/acme/plugin-marketplace.git"
plugins = ["dev"]

[[marketplaces]]
name = "claude-only-thing"
url  = "https://github.com/acme/claude-extras.git"
tools = ["claude"]
```

## Editor validation

Point your editor at a file's schema to get validation and autocomplete.

- **`agentic.json`**: the `$schema` key, in editors such as VS Code. New files have it; add it to an older one:

    ```json
    {
      "$schema": "https://dylanvgils.github.io/agentic-cli/schemas/agentic.schema.json"
    }
    ```

- **`.agenticrc.toml`**: a `#:schema` comment on the first line, in [`taplo`](https://taplo.tamasfe.dev/)-based editors, such as VS Code's "Even Better TOML" extension or Neovim's `taplo` server:

    ```toml
    #:schema https://dylanvgils.github.io/agentic-cli/schemas/agenticrc.schema.json
    ```

- **`.agentic/tools` files**: the same comment with their own schema, see [your own tool](tools.md#your-own-tool).

## Setting approval

The agent can edit `.agenticrc.toml` and tool files, so a changed key below needs your approval before a command uses it. Non-interactive commands fail until approved, and a file symlinked to another project's asks again.

Removing an approved file also needs your approval, even if you only switched to a git branch without it.

Commands that don't need Docker, such as `agentic status` and `agentic config`, never ask. They ignore an unapproved `docker_context`.

The prompt shows each changed key, what it controls and what was added (`+`), removed (`-`) or reordered, a screen at a time. It warns when a new [tool](tools.md#your-own-tool) reuses a name. For an update, it also says to run `agentic build` to apply all `[build]` changes.

| Keys                                                                                                                                         | Asked by                                                                                                 |
| -------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------- |
| `root`, `namespace`, `docker_context`                                                                                                        | run, build and update; any Docker command if `docker_context` is set or was removed, or for a new `root` |
| `build.*`                                                                                                                                    | `agentic build`, `agentic update`, the update `agentic run` offers                                       |
| `run.allowed_tools`                                                                                                                          | run, build and update                                                                                    |
| `marketplaces`, other `run.*` (except limits, `sandbox_dirs`, `sandbox_dirs_storage`, `check_updates`, `instructions`, `proxy.integrations`) | `agentic run`                                                                                            |
| [`.agentic/tools`](tools.md#your-own-tool) files                                                                                             | run, build and update                                                                                    |

## Merge semantics

The file closest to the filesystem root is the _outermost_. The file in `$PWD` is the _innermost_.

- **List keys** (`bases`, `apt_packages`, `aqua_packages`, `custom_installs`, `mounts`, `sandbox_dirs`, `env`, `ports`, `args` per tool, `proxy.allowed_hosts`, `proxy.allowed_paths`, `proxy.credentials`, `proxy.integrations`, `marketplaces`) add up, outermost first.
- **Scalar keys** take the innermost value. Booleans count as scalars, so `enabled = false` in an inner file overrides an outer `true`.
- **`versions`** is resolved per key, so a child can pin `java` and still inherit `node`. An empty value counts as unset.
- **`instructions.custom`** adds up like a list, joined by blank lines.
- **`allowed_tools`** intersects: a tool must be in every file that sets it. No tool in common is an error. `root = true` drops parent lists.

Example, with `root = true` keeping configs above `~/projects` out:

```toml
# ~/projects/.agenticrc.toml (outermost)
root = true

[build]
apt_packages = ["make"]

[run]
cpus = "4"
```

```toml
# ~/projects/my-project/.agenticrc.toml (innermost)
[build]
apt_packages = ["gcc"]

[run]
cpus = "8"
```

Result: `apt_packages = ["make", "gcc"]` and `cpus = "8"`.

To share or back up the merged result, export it as one standalone file. It holds only the keys your files set, with `root = true` so parent files don't merge in again. Your own tools aren't included, so copy `.agentic/tools` too:

```bash
agentic config --format toml > agenticrc-backup.toml
```

## Precedence

For a scalar, the flag wins, then the innermost file, then the default. Exceptions:

| Setting             | Resolution order                                                                                                                |
| ------------------- | ------------------------------------------------------------------------------------------------------------------------------- |
| `versions`          | `--<layer>` (e.g. `--java 17`), then `[build.versions]` per key, then the bundled default                                       |
| `[run.dind]` limits | `--dind-*` flag, then `[run.dind]`, then the tool's resolved value                                                              |
| `docker_context`    | `--docker-context`, then the innermost file, then `agentic.json`, then the Docker CLI's own choice (including `DOCKER_CONTEXT`) |

A command that uses Docker stops when it can't read `.agenticrc.toml`, `agentic.json` or `state.json`. With `--docker-context`, it stops only if it needs another setting from the file.

List settings combine instead:

| Setting                 | How it combines                                                                                                              |
| ----------------------- | ---------------------------------------------------------------------------------------------------------------------------- |
| `bases`, `apt_packages` | Files (outermost first), then `--base`/`--apt`. Duplicates removed.                                                          |
| `aqua_packages`         | Files (outermost first). Duplicates removed.                                                                                 |
| `mounts`                | Files and `--volume` combined                                                                                                |
| `sandbox_dirs`          | Files. Duplicates removed. A `mounts` or `--volume` entry for the same dir replaces it.                                      |
| `ports`                 | `--port`, then files. A `--port` replaces a file's port with the same host port; otherwise a host port can only appear once. |
| `env`                   | Files, then `--env`. The last value for a key wins. Some names are [reserved](volumes-and-ports.md#environment-variables).   |
| `args`                  | Files, then the args after the tool name                                                                                     |
| `marketplaces`          | `agentic.json`, then files. A repo in both counts once, with the `agentic.json` name and all plugins.                        |

`--base-exact` and `--apt-exact` replace the list instead of adding to it. They ignore config files and, during `agentic update`, the list the image was built with.

`--base-exact=` or `--apt-exact=` (empty) means none at all. Each can't be combined with its non-exact flag.

## Mount variable expansion

Mount strings (`mounts`, `--volume`) expand these placeholders at runtime. The `${VAR}` form works too.

| Placeholder       | Side of `:`       | Expands to                                 |
| ----------------- | ----------------- | ------------------------------------------ |
| `~`, `$HOME`      | host (left)       | Your home directory                        |
| `$PWD`            | host (left)       | Current directory, mounted as `/workspace` |
| `$CONTAINER_HOME` | container (right) | Container home (e.g. `/home/claude`)       |

Single-quote them so your shell doesn't expand them first:

```bash
agentic run --volume '~/custom:$CONTAINER_HOME/.custom:rw' claude
```
