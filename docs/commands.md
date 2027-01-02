# Commands

```bash
agentic [global flags] <command> [flags] [args...]
```

Run `agentic help <command>` for all flags. See [Tools](tools.md) for the tools.

| Command                                        | Description                                                                                                                                                     |
| ---------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `run <tool> [args...]`                         | Run a tool from the current directory                                                                                                                           |
| `run <tool> -- <cmd> [args]`                   | Run a command (e.g. `bash`) instead of the tool. See [below](#running-a-command).                                                                               |
| `build <tool\|--all>`                          | Build image(s). See [Images](images.md).                                                                                                                        |
| `update <tool\|--all>`                         | Rebuild image(s) with the latest tool version, `--all` for every namespace                                                                                      |
| `clean <tool\|--all>`                          | Remove a tool's image and its msb copies, or every agentic image with `--all`, except what running tools use. See [Freeing space](disk-space.md#freeing-space). |
| `prune`                                        | [Free disk space](disk-space.md#freeing-space) without removing tool images                                                                                     |
| `image <list\|prune>`, `images`                | List built images, or remove the untagged ones rebuilds left behind                                                                                             |
| `inspect <tool>`                               | Show full detail for one tool's image                                                                                                                           |
| `instructions <tool>`                          | Preview the [environment instructions](environment-instructions.md)                                                                                             |
| `ps`                                           | List running agentic containers and VMs, `--all` for every namespace                                                                                            |
| `status`                                       | Show Docker and microsandbox availability, the Docker context, and how many agentic containers (sidecars included) and VMs are running                          |
| `config`                                       | Show the merged [configuration](config.md)                                                                                                                      |
| `namespace <list\|prune>`, `namespaces`        | List namespaces, or remove all images in one, except those active runs use                                                                                      |
| `volume <create\|list\|remove>`, `volumes`     | Manage [named volumes](volumes-and-ports.md#volumes)                                                                                                            |
| `marketplace <list\|prune>`, `marketplaces`    | Manage [marketplace](marketplaces.md) clones                                                                                                                    |
| `proxy <build\|update\|clean\|log>`            | Manage the [egress proxy](egress-proxy.md) image, or show [what the proxy flagged](proxy-log.md) in a run                                                       |
| `secret <set\|list\|remove\|prune>`, `secrets` | Manage [stored secrets](credential-injection.md#stored-secrets), such as GitHub tokens                                                                          |
| `aqua <search\|update>`                        | Search the aqua registry, or bump pinned [aqua packages](images.md#updating-aqua-packages) to their latest versions                                             |
| `migrate`                                      | Update the data directory's layout, which most commands do by themselves; use it to retry a failed migration                                                    |
| `upgrade`                                      | Upgrade agentic. See [Installation](installation.md#updating).                                                                                                  |
| `version`                                      | Show version information, including the Docker CLI and microsandbox versions                                                                                    |
| `completion <bash\|zsh\|fish\|powershell>`     | Print a [shell completion](shell-setup.md) script                                                                                                               |
| `aliases`                                      | Print [shell aliases](shell-setup.md) for installed tools                                                                                                       |

When `build`, `update`, `clean`, `namespace prune`, `volume remove`, `marketplace prune` or `aqua update` handles several items, one that fails doesn't stop the others. The command then exits with code 1 and names the failed ones.

Commands that ask before removing or overwriting something take `--yes` to skip the question. Without a terminal, such as in a script, they fail unless you pass it. Only `prune` goes on, and keeps the build cache.

## Run arguments

agentic's flags go before the tool name. Everything after it goes to the tool:

```bash
agentic run --dind claude --resume         # --dind for agentic, --resume for Claude
agentic run --runtime microsandbox claude  # run in a microVM instead
agentic run --dry-run claude               # print the docker or msb commands, start nothing
```

`--namespace` picks a separate image set, named `<namespace>-<tool>`. See [Per-project image set](recipes.md#per-project-image-set).

## Running a command

`agentic run <tool> -- <cmd>` runs a command in the tool's sandbox, e.g. `-- bash` for a shell. It skips the image entrypoint and [`[run.args]`](config.md#runargs), so these aren't set up:

- [Proxy integrations](egress-proxy.md#tools-that-ignore-proxy-env-vars): Maven gets no proxy settings, so its downloads fail.
- [Java CA trust](credential-injection.md#how-it-works): Java's TLS to credential and path-limited hosts fails, and to every host with msb's own proxy rules.
- With [agentic-proxy in a VM](egress-proxy.md#with-microsandbox) and `--dind`: inner containers get no proxy, unless the run has a [`docker-registry`](docker-in-docker.md#private-registries) credential.
- [Marketplaces](marketplaces.md): not registered, and their plugins aren't installed.

## Global flags

Every command accepts these:

| Flag                      | Effect                                                                                                                                                                  |
| ------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--home <dir>`            | Use another [data directory](disk-space.md#data-directory) than `$AGENTIC_HOME`                                                                                         |
| `--docker-context <name>` | Use a [Docker context](https://docs.docker.com/engine/manage-resources/contexts/) other than the active one or the [`docker_context`](config.md#top-level-keys) default |
