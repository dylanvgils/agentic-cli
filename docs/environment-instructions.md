# Environment instructions

Each run writes a block into the tool's global instructions file (see [Tools](tools.md)) that tells the model about its sandbox, so it doesn't waste turns on things that fail. The project's own `CLAUDE.md`/`AGENTS.md` wins on conflicts. Configure it with [`[run.instructions]`](config.md#runinstructions).

## What it covers

- **What's installed**: the base toolchain, runtimes, apt and aqua packages and custom installs, read from the built image.
- **What's restricted**: writable paths, resource limits and privileges. In a container that's a read-only root and dropped capabilities; with the [microsandbox runtime](microsandbox.md), a writable root that's discarded when the VM exits.
- **Network**, unless the proxy is off: no direct internet access, the allowlist, and a note to tell you about blocked hosts so you can allow them.
- **Forwarded ports**, with [`--port`](volumes-and-ports.md#forwarding-ports): which ports you open on your machine, and how to show a `--dind` container on one.
- **Docker**, with `--dind`: how to reach the daemon and its ports, which paths it can bind mount, its limits, and the registries it's logged in to or can only pull from.
- **Your own text** from `custom`, appended last.

## Preview

```bash
agentic instructions claude
agentic instructions claude --no-proxy --runtime microsandbox
agentic instructions claude --no-proxy --dind --port 3000
```

It takes the same proxy, `--dind`, `--port`, `--runtime` and limit flags as `agentic run`, and prints the whole file as that run would see it, except mounts you add with `--volume`.

## How the file is handled

- The rest of the file is left alone, including notes the tool saves there, even with `enabled = false`.
- Each run works on a private copy and saves its notes when the tool exits (or the [watchdog](security-model.md#leftover-risk) does). Notes that concurrent runs add at the end are combined; if one edits existing notes, the last to exit wins.
- The file must be a regular file inside `$AGENTIC_HOME/tools`; a symlink is refused.
