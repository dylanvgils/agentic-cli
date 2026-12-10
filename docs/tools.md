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
