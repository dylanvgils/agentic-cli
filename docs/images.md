# Images

Each tool runs from an image built on your machine. `agentic build` builds it, `agentic update` rebuilds it with the latest tool version, and `agentic clean` removes it.

```bash
agentic build claude                  # one tool
agentic build --all                   # all tools
agentic build claude --base node,java # add Node.js and Java
agentic build claude --no-cache       # fully fresh build
agentic build claude --pull           # refresh base images, keep the rest of the cache
```

`--cache-from` and `--cache-to` pass an external build cache to `docker build`, for example `type=registry,ref=registry.example.com/agentic-cache` to share layers between machines or CI runs. Both are repeatable and take [Docker's cache backend syntax](https://docs.docker.com/build/cache/backends/).

`agentic inspect <tool>` shows an image's layers, apt packages, aqua packages, custom installs, tool version, build time, last base-image pull, the agentic version that built it and whether it trusts the [egress proxy](egress-proxy.md) CA.

## Runtime layers

Debian is the root layer. It always includes curl, wget, git, gpg, jq and Python 3 (interpreter and standard library, no pip). `--base` adds runtimes on top of it (Node.js is installed with NVM):

```
debian
  ├── docker ← --base docker (CLI only, for --dind)
  ├── dotnet ← --base dotnet
  ├── go     ← --base go
  ├── java   ← --base java
  └── node   ← --base node
        └── tool
```

| Flag                         | Result                         |
| ---------------------------- | ------------------------------ |
| _(none)_                     | debian only                    |
| `--base node,java`           | debian + Node.js + Java        |
| `--base node,java,dotnet`    | debian + Node.js + Java + .NET |
| `--base node,java --java 17` | debian + Node.js + Java 17     |
| `--node 22`                  | debian + Node.js v22           |

`--base` adds to the `bases` in `.agenticrc.toml`. `--base-exact` replaces them (see [Precedence](config.md#precedence)). Both tab-complete the layer names.

## Versions and updates

- Default versions are built into the binary (see `agentic build --help`). Pin one per build with `--debian`, `--node`, `--java`, `--dotnet`, `--go` or `--docker`, or per project with [`[build.versions]`](config.md#build).
- `agentic update` reuses the runtimes, versions, apt packages, aqua packages and custom installs the image was built with, and ignores `[build]` in `.agenticrc.toml`. Only an explicit `--base`, `--apt`, `--<layer>` or `--*-exact` flag changes them, and `agentic build` picks up config edits. Unchanged layers stay cached. `--no-cache` rebuilds them anyway.
- Custom installs are kept in the [data directory](disk-space.md#data-directory). If an image's aren't there (built on another machine, by an older agentic, or the directory was wiped), `agentic update` takes their commands from `.agenticrc.toml` and warns about any it can't find.
- `agentic update` prints `version: X -> Y` (or `X (up to date)`) before it starts.
- Base images use floating tags, so registries publish patches under the same tag. `agentic update` pulls them at most once every 24h per image, even when the tool is current. `--pull` forces a check and `--pull=false` turns it off. `agentic build` only pulls with `--pull`.
- `agentic run` checks for a newer tool version at most every 6 hours, and in a terminal offers to update first. Saying no, or a non-interactive run, prints a notice and starts the current version. A successful `agentic build` or `agentic update` of the tool restarts that 6-hour wait. Turn it off with `check_updates = false` under `[run]`.

## Extra apt packages

`--apt` installs extra Debian packages. They're checked with `apt-cache show` before the build starts.

```bash
agentic build claude --apt make,gcc   # or repeat: --apt make --apt gcc
```

`--apt` adds to `apt_packages` in `.agenticrc.toml`, and `--apt-exact` replaces them (see [Precedence](config.md#precedence)).

## Custom installs

For tools that aren't packaged for apt (e.g. `helm`), see [`aqua_packages`](config.md#aqua-packages), or [`[[build.custom_installs]]`](config.md#buildcustom_installs) for anything else.

## Registry proxy

To pull Docker Hub images through a registry proxy (Harbor, Nexus, Artifactory, an ECR pull-through cache):

1. Run `docker login` for the registry.
2. Set `registry` in `agentic.json`. Agentic prefixes every base image name with it.

```json
{
  "registry": "myregistry.example.com"
}
```

To use a registry for one build only:

```bash
agentic build claude --registry myregistry.example.com
```

## Install script checksums

Install scripts for Claude, Copilot and OpenCode are checked against a pinned SHA256 before they run, not piped straight into `bash`. A daily job opens a PR when an upstream script changes. If a build fails on a stale checksum before that PR lands, `--skip-install-checksum` skips the check for that build.
