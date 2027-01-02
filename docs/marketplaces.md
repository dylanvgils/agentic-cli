# Marketplaces

Share git plugin repos (skills, agents, commands, hooks, MCP servers) with your tools. List them under [`[[marketplaces]]`](config.md#marketplaces), or [for every project](#use-in-every-project).

- Before each run, agentic clones or updates each marketplace on the host with your own git auth (`git fetch` + `git reset --hard`), so no credentials enter the sandbox. `git` must be on your `PATH`.
- A failed first clone fails the run. A failed update warns and reuses the existing clone.
- Clones live in `$AGENTIC_HOME/marketplaces/<slug>-<hash>/`, one per `url`, shared by every project that uses it.
- Each clone is mounted read-only at `~/marketplaces/<name>` and registered with the tool. A failed registration only warns.

Prefer `https://` URLs. For SSH, load your key in `ssh-agent`, or each run asks for its passphrase.

## Use in every project

Starting a tool removes marketplaces the project doesn't list. To keep one everywhere, add it to [`agentic.json`](config.md#agenticjson):

```json
{
  "marketplaces": [
    {
      "name": "acme-plugins",
      "url": "https://github.com/acme/plugin-marketplace.git",
      "plugins": ["dev"]
    }
  ]
}
```

See [Precedence](config.md#precedence) for how it combines with a project's list.

## Install plugins

List plugins under `plugins` to install and enable them on every start:

```toml
[[marketplaces]]
name = "acme-plugins"
url = "https://github.com/acme/plugin-marketplace.git"
plugins = ["dev"]
```

- Images built before agentic supported this need an `agentic build` first.
- To turn a plugin off, remove it from `plugins` and disable it in the tool.
- Plugins are shared with other projects using the same marketplace, and uninstalled with it.
- A plugin that downloads from another host needs it in [`allowed_hosts`](egress-proxy.md#allowlist).
- A failed install only warns. Plugins that install by running a command always fail; install those by hand.

## Manage clones

```bash
agentic marketplace list    # one row per clone and name, with what uses it (alias: ls, or agentic marketplaces)
agentic marketplace prune   # remove unused clones
```

Usage is tracked in `$AGENTIC_HOME/marketplaces/index.json`. If it's unreadable, `list` and `prune` fail and runs warn until you fix or delete it.

`prune` keeps a clone while `agentic.json` or any project's current config still names it, and leaves clones agentic didn't create alone. If a project's config can't be read, `prune` warns and keeps the clones that project used. `agentic clean` doesn't touch clones.
