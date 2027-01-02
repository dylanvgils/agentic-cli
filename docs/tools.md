# Tools

What each tool gets on top of the [mounts every tool gets](volume-mounts.md#all-tools). The [egress proxy](egress-proxy.md) blocks all other hosts, so add your model provider's with `allowed_hosts`. Mount host paths are under `$AGENTIC_HOME/tools`, container paths under `$CONTAINER_HOME`.

## Claude Code

- **Command**: `claude`
- **Sign in**: login prompt on first start
- **Allowed hosts**: `.anthropic.com`, `.claude.ai`, `.claude.com`
- **Instructions file**: `~/.claude/CLAUDE.md`

| Host path             | Container path | Purpose                     |
| --------------------- | -------------- | --------------------------- |
| `claude/data`         | `.claude`      | Sessions, memory and config |
| `claude/.claude.json` | `.claude.json` | Login, created as `{}`      |

## GitHub Copilot CLI

- **Command**: `copilot`
- **Sign in**: `/login` in a one-time `agentic run --no-proxy copilot`, as it needs `github.com`
- **Allowed hosts**: `.githubcopilot.com`, `api.github.com`, `docs.github.com`
- **Instructions file**: `~/.copilot/copilot-instructions.md`

| Host path          | Container path | Purpose                        |
| ------------------ | -------------- | ------------------------------ |
| `copilot/data`     | `.copilot`     | Login and config               |
| tmpfs (1 GB, exec) | `.cache`       | Cache (Copilot ignores `/tmp`) |

## OpenCode

- **Command**: `opencode`
- **Sign in**: `agentic run opencode auth login`, after allowing your provider's hosts
- **Allowed hosts**: `opencode.ai`
- **Instructions file**: `~/.config/opencode/AGENTS.md`

| Host path         | Container path          | Purpose                   |
| ----------------- | ----------------------- | ------------------------- |
| `opencode/data`   | `.opencode`             | App data                  |
| `opencode/share`  | `.local/share/opencode` | XDG data                  |
| `opencode/state`  | `.local/state/opencode` | XDG state (logs, history) |
| `opencode/cache`  | `.cache/opencode`       | XDG cache                 |
| `opencode/config` | `.config/opencode`      | XDG config                |

## Pi

- **Command**: `pi`
- **Sign in**: `/login` in the tool, after allowing your provider's hosts
- **Allowed hosts**: `pi.dev`
- **Instructions file**: `~/.pi/agent/AGENTS.md`
- **Image**: always includes Node.js, ripgrep and fd

| Host path | Container path | Purpose                             |
| --------- | -------------- | ----------------------------------- |
| `pi/data` | `.pi/agent`    | Login, settings, sessions, packages |

## Your own tool

Define a tool agentic doesn't ship in `.agentic/tools/<name>.toml`. It applies to the directory holding `.agentic` and all subdirectories.

The name:

- Is the command the install script installs.
- Is a lowercase letter, then up to 31 lowercase letters or digits.
- Is unique across levels and not a built-in tool's.
- Isn't `proxy`, `dind`, `aqua`, `dockerd`, a runtime (`debian`, `docker`, `dotnet`, `go`, `java`, `node`) or a default Debian user or group (`root`, `mail`, ...), and doesn't start with `base`.

To add a tool:

1. Get the SHA-256 of the tool's install script:

    ```bash
    curl -fsSL https://example.test/install.sh | sha256sum
    ```

2. Create `.agentic/tools/mytool.toml`:

    ```toml
    #:schema https://dylanvgils.github.io/agentic-cli/schemas/agentic-tool.schema.json

    [install]
    url = "https://example.test/install.sh"
    checksum = "<sha256 from step 1>"
    version_command = "mytool --version"

    [run]
    allowed_hosts = ["api.example.test"]
    instructions = "$CONTAINER_HOME/.mytool/AGENTS.md"

    [[run.state]]
    name = "data"
    path = "$CONTAINER_HOME/.mytool"
    ```

    If the script installs into the home dir, add to `[install]`:

    ```toml
    as_user = true
    path_dirs = [".local/bin"]
    ```

3. Build it, [approve](config.md#setting-approval) it when asked, and run it:

    ```bash
    agentic build mytool
    agentic run mytool
    ```

agentic remembers the definition each image was built from:

- In the project, `build`, `run` and `update <tool>` use its current file. `run` warns when the image differs.
- Elsewhere, and with `update --all`, each image keeps its own definition.
- `agentic run` doesn't offer updates for your own tool, so run `agentic update <tool>` yourself.
- `agentic clean` forgets a definition with its last image. `--data` also [removes the tool's data](disk-space.md#freeing-space).
- `agentic prune` forgets every definition no image was built from.
- Both only see the current Docker context: an image in another may need a rebuild in its project.

### Tool file keys

Keys are optional unless marked required.

`[install]` is how the tool gets into its image:

| Key               | Type   | Description                                                            | Default |
| ----------------- | ------ | ---------------------------------------------------------------------- | ------- |
| `url`             | string | Required. The vendor's `https://` install script, without query string | -       |
| `checksum`        | string | Required. The script's SHA-256 in lowercase hex                        | -       |
| `args`            | list   | Arguments passed to the script; `$VAR` isn't expanded                  | -       |
| `after`           | list   | Shell commands run after the script                                    | -       |
| `path_dirs`       | list   | Dirs to put on `PATH`, relative to the tool user's home                | -       |
| `as_user`         | bool   | Run the script as the tool user instead of root                        | `false` |
| `version_command` | string | Required. Prints the installed version                                 | -       |

`[build]` is what else the image gets:

| Key            | Type  | Description                                                              |
| -------------- | ----- | ------------------------------------------------------------------------ |
| `bases`        | list  | Runtime layers the tool needs (`node`, `java`, `dotnet`, `go`, `docker`) |
| `apt_packages` | list  | Debian packages the tool needs                                           |
| `home_dirs`    | list  | Relative paths of dirs created in the tool user's home                   |
| `env`          | table | Environment variables set in the image, except those agentic manages     |

`[run]` is what each run gets:

| Key                  | Type           | Description                                                                                 |
| -------------------- | -------------- | ------------------------------------------------------------------------------------------- |
| `allowed_hosts`      | list           | Hosts for the [egress allowlist](egress-proxy.md): a name, an IP or `*.example.com`         |
| `credential_presets` | list           | [Credential presets](credential-injection.md) the tool uses                                 |
| `instructions`       | string         | File for the [environment instructions](environment-instructions.md), inside a `state` path |
| `state`              | list of tables | Container dirs kept across runs, see below                                                  |

Each `[[run.state]]` entry:

| Key    | Type   | Description                                                                              |
| ------ | ------ | ---------------------------------------------------------------------------------------- |
| `name` | string | Required. The host dir in `$AGENTIC_HOME/tools/<tool>`, matching `^[a-z0-9][a-z0-9_-]*$` |
| `path` | string | Required. The container dir, under `$CONTAINER_HOME/`, without `:` or `\`                |
