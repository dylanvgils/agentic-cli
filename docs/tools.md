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

A project can define a tool agentic doesn't ship, in its `.agenticrc.toml`.

1. Get the SHA-256 of the tool's install script:

   ```bash
   curl -fsSL https://example.test/install.sh | sha256sum
   ```

2. Add a `[[tools]]` entry with the script, its checksum and how to check the install:

   ```toml
   [[tools]]
   name = "mytool"
   install_url = "https://example.test/install.sh"
   install_checksum = "<sha256 from step 1>"
   version_command = "mytool --version"
   allowed_hosts = ["api.example.test"]
   state = [{ name = "config", path = "$CONTAINER_HOME/.mytool" }]
   instructions = "$CONTAINER_HOME/.mytool/AGENTS.md"
   ```

3. Build and run it:

   ```bash
   agentic build mytool
   agentic run mytool
   ```

Every key is in [`[[tools]]`](config.md#tools). The entry needs your [approval](config.md#setting-approval), like other keys that reach past the container. The tool gets the [mounts every tool gets](volume-mounts.md#all-tools) plus its `state` dirs, mounted from `$AGENTIC_HOME/tools/<name>/<state name>`.

agentic remembers each tool it builds, so `agentic ps`, `update` and `clean` know it from any directory. When the project's entry changes, `agentic run` warns until you build the tool again. Removing its last image with `agentic clean` forgets it.
