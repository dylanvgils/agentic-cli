# Tools

What each tool gets on top of the [mounts every tool gets](volume-mounts.md#all-tools). Add your model provider's hosts with `allowed_hosts`. Mount host paths are under `$AGENTIC_HOME/tools`, container paths under `$CONTAINER_HOME`.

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
- **Sign in**: `/login` in the tool
- **Allowed hosts**: `.githubcopilot.com`, `api.github.com`, `docs.github.com`
- **Instructions file**: `~/.copilot/copilot-instructions.md`

| Host path          | Container path | Purpose                        |
| ------------------ | -------------- | ------------------------------ |
| `copilot`          | `.copilot`     | Login and config               |
| tmpfs (1 GB, exec) | `.cache`       | Cache (Copilot ignores `/tmp`) |

## OpenCode

- **Command**: `opencode`
- **Sign in**: `agentic run opencode auth login`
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
- **Sign in**: `/login` in the tool
- **Allowed hosts**: `pi.dev`
- **Instructions file**: `~/.pi/agent/AGENTS.md`
- **Image**: always includes Node.js, ripgrep and fd

| Host path      | Container path | Purpose                             |
| -------------- | -------------- | ----------------------------------- |
| `pi/agent`     | `.pi/agent`    | Login, settings, sessions, packages |
| tmpfs (1 GB)   | `.npm`         | npm cache                           |

## Your own tool

A project can define a tool agentic doesn't ship, in its own file `.agentic/tools/<name>.toml`. Like `.agenticrc.toml`, a `.agentic/tools` dir can sit at any level and applies to the directories below it. The file name is the tool's name: a lowercase letter, then up to 31 lowercase letters or digits, unique across levels and not a built-in tool's name.

1. Get the SHA-256 of the tool's install script:

   ```bash
   curl -fsSL https://example.test/install.sh | sha256sum
   ```

2. Create `.agentic/tools/mytool.toml` with the script, its checksum and how to check the install:

   ```toml
   #:schema https://raw.githubusercontent.com/dylanvgils/agentic-cli/main/schemas/agentic-tool.schema.json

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

3. Build and run it:

   ```bash
   agentic build mytool
   agentic run mytool
   ```

The tools need your [approval](config.md#setting-approval), like other settings that reach past the container. The tool gets the [mounts every tool gets](volume-mounts.md#all-tools) plus its `run.state` dirs, mounted from `$AGENTIC_HOME/tools/<name>/<state name>`.

agentic remembers each tool it builds, so `agentic ps`, `update` and `clean` know it from any directory. When the tool's file changes, `agentic run` warns until you build the tool again. Removing its last image with `agentic clean` forgets it; `agentic clean <tool> --all --data` also removes its data, and works after you deleted the tool's file.

### Tool file keys

`[install]` is how the tool gets into its image:

| Key               | Type   | Description                                                  | Default |
| ----------------- | ------ | ------------------------------------------------------------ | ------- |
| `url`             | string | The vendor's `https://` install script, without query string | -       |
| `checksum`        | string | The script's SHA-256 in lowercase hex                        | -       |
| `args`            | list   | Arguments passed to the script                               | -       |
| `after`           | list   | Shell commands run after the script                          | -       |
| `as_user`         | bool   | Run the script as the tool user instead of root              | `false` |
| `version_command` | string | Prints the installed version; also checks the install worked | -       |

`[build]` is what else the image gets:

| Key            | Type  | Description                                                              |
| -------------- | ----- | ------------------------------------------------------------------------ |
| `bases`        | list  | Runtime layers the tool needs (`node`, `java`, `dotnet`, `go`, `docker`) |
| `apt_packages` | list  | Debian packages the tool needs                                           |
| `home_dirs`    | list  | Dirs created in the tool user's home                                     |
| `env`          | table | Environment variables set in the image                                   |

`[run]` is what each run gets:

| Key                  | Type           | Description                                                                    |
| -------------------- | -------------- | ------------------------------------------------------------------------------ |
| `allowed_hosts`      | list           | Hosts the tool always needs, added to the [egress allowlist](egress-proxy.md) |
| `credential_presets` | list           | [Credential presets](credential-injection.md) the tool uses                    |
| `instructions`       | string         | The tool's global instructions file, inside one of the `state` paths, for [environment instructions](environment-instructions.md) |
| `state`              | list of tables | Container dirs kept across runs, as `[[run.state]]` with the keys below        |

Each `[[run.state]]` entry:

| Key    | Type   | Description                                                                 |
| ------ | ------ | --------------------------------------------------------------------------- |
| `name` | string | The dir in `$AGENTIC_HOME/tools/<tool>`, must match `^[a-z0-9][a-z0-9_-]*$` |
| `path` | string | The container dir, under `$CONTAINER_HOME/`                                 |
