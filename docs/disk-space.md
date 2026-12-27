# Data and disk space

## Data directory

`$AGENTIC_HOME` (default `~/.agentic`, on Windows `%APPDATA%\agentic`) holds:

- `agentic.json`, `state.json` - your [settings](config.md#agenticjson) and [approvals](config.md#statejson).
- `secrets/` - [stored secrets](credential-injection.md#stored-secrets) without an OS keychain.
- `tools/<tool>/` - each tool's state, such as logins and sessions. See [Volume mounts](volume-mounts.md) for the paths.
- `marketplaces/` - [marketplace](marketplaces.md) clones.
- `logs/<YYYYMMDD>-<HHMMSS>-<id>/` - one dir per run, kept for [`log_retention_days`](config.md#agenticjson):
    - `commands.jsonl` - every `docker` and `msb` command of the run, with start time, exit code and duration. `--env` values show as `***`.
    - `proxy.jsonl` - the proxy's [access log](egress-proxy.md#access-log), with the proxy on.
- `custom-installs/` - the [custom installs](config.md#buildcustom_installs) each image was built with, for `agentic update`. `agentic prune` removes unused ones.
- `custom-tools/` - the [custom tool](tools.md#your-own-tool) definitions each image was built from. `agentic prune` removes unused ones.

`--home` overrides it for one command: `agentic --home /opt/agentic run claude`.

## Freeing space

`build`, `update` and `proxy build` remove the untagged images a rebuild leaves behind (`agentic image prune` does just that). To free more:

```bash
agentic prune           # asks before clearing the build cache
agentic prune --yes     # clears it without asking
agentic prune --logs    # also removes every run's logs
```

`prune` removes the following, except what active runs use:

- Sidecars and run networks that interrupted runs left behind.
- Untagged agentic images.
- Stored [custom installs](config.md#buildcustom_installs) and [custom tool](tools.md#your-own-tool) definitions that no image was built with. Only images in the active [Docker context](commands.md#global-flags) count. `agentic update` of an image in another one then [handles its custom installs as missing](images.md#versions-and-updates).
- Docker's unused build cache, including that of your other builds, so the next build may be slower.

To remove tool images, see `agentic clean` in [Commands](commands.md). To also remove a tool's data, such as its login:

```bash
agentic clean claude --data          # asks first
agentic clean --all --data           # every image and every tool's data; --yes skips the question
```

`prune` and `clean` keep [named volumes](volumes-and-ports.md#volumes) and [marketplace clones](marketplaces.md#manage-clones):

```bash
agentic volume remove --all
agentic marketplace prune
```

All namespaces share a tool's data. Data of running tools is kept, but only those in the active [Docker context](commands.md#global-flags) are seen.
