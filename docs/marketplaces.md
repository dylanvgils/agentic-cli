# Marketplaces

Share git plugin repos (skills, agents, commands, hooks, MCP servers) with your tools. List them under [`[[marketplaces]]`](config.md#marketplaces).

- Before each run, agentic clones or updates each marketplace on the host with your own git auth (`git fetch` + `git reset --hard`), so no credentials enter the container. `git` must be on your `PATH`.
- A failed first clone fails the run. A failed update warns and reuses the existing clone.
- Clones live in `$AGENTIC_HOME/marketplaces/<slug>-<hash>/`, one per `url`, shared by every project that uses it.
- Each clone is mounted read-only at `~/marketplaces/<name>` and registered with the tool. Removing an entry unregisters it on the next run. Copilot only warns when registration fails.

## Install plugins

List plugins under `plugins` to install and enable them every time Claude Code starts. Copilot ignores the key for now:

```toml
[[marketplaces]]
name = "acme-plugins"
url = "git@github.com:acme/plugin-marketplace.git"
plugins = ["dev"]
```

- Images built before this key existed ignore it. Run `agentic build` first.
- A listed plugin you disable in Claude Code is enabled again on the next start. To turn it off, remove it from `plugins`.
- Removing a name doesn't uninstall the plugin, it only stops agentic from enabling it. Removing the whole marketplace does uninstall its plugins.
- A failed install only warns: Claude Code still starts and the other plugins are still tried.
- Plugins that install by running a command fail with a warning, as they need your confirmation. Install those by hand.

## Manage clones

```bash
agentic marketplace list    # one row per clone and name, with the projects using it (alias: ls, or agentic marketplaces)
agentic marketplace prune   # remove clones no project uses anymore
```

Usage is tracked in `$AGENTIC_HOME/marketplaces/index.json`. If it's unreadable, `list` and `prune` fail and runs warn until you fix or delete it.

`prune` keeps a clone while any project's current config still names it, and leaves clones agentic didn't create alone. `agentic clean` doesn't touch clones.
