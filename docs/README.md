# Docs

For LLMs: [llms.txt](https://dylanvgils.github.io/agentic-cli/llms.txt) indexes the user pages, [llms-full.txt](https://dylanvgils.github.io/agentic-cli/llms-full.txt) has them in one file.

## Get started

- [Overview](overview.md) - what agentic is, its features, and why
- [Installation](installation.md) - install, verify, upgrade, uninstall, build from source
- [First run](first-run.md) - build, trust and sign in
- [Comparison](comparison.md) - agentic vs Docker Sandboxes (`sbx`)

## Guides

- [Shell setup](shell-setup.md) - aliases and tab completion
- [Volumes, ports and env vars](volumes-and-ports.md) - extra mounts, forwarded ports, env vars
- [Images](images.md) - runtimes, versions, apt packages, registry proxy
- [Egress proxy](egress-proxy.md) - limit and log a tool's network access
- [Proxy log](proxy-log.md) - what the proxy blocked in a run, and why
- [Credential injection](credential-injection.md) - API keys the agent never sees
- [Docker-in-Docker](docker-in-docker.md) - a Docker daemon for the tool, never the host's
- [Microsandbox runtime](microsandbox.md) - run a tool in a microVM
- [Marketplaces](marketplaces.md) - share plugin repos with tools
- [Data and disk space](disk-space.md) - what agentic stores and how to free space
- [Recipes](recipes.md) - Java build tools, per-project images, Copilot without telemetry

## Reference

- [Commands](commands.md) - every command and the global flags
- [Configuration](config.md) - `agentic.json` and `.agenticrc.toml` keys, merge and precedence
- [Tools](tools.md) - each tool's sign in, allowed hosts, instructions file, image and mounts
- [Volume mounts](volume-mounts.md) - what's mounted into every tool, and mount safety checks
- [Environment instructions](environment-instructions.md) - what each run tells the model about its sandbox

## Explanation

- [Security model](security-model.md) - each isolation layer, what it stops, and the risk that's left

## Contributing

- [Development](development.md) - build, test, repo layout, releasing
- [Lifecycle](lifecycle.md) - what every command and `agentic run` do, step by step
- [Dockerfile DSL](dockerfile-dsl.md) - the Go DSL that generates the Dockerfiles
