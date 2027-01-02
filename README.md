# Agentic CLI

[![CI](https://github.com/dylanvgils/agentic-cli/actions/workflows/ci.yml/badge.svg)](https://github.com/dylanvgils/agentic-cli/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/dylanvgils/agentic-cli)](https://github.com/dylanvgils/agentic-cli/releases/latest)
[![Coverage](https://sonarcloud.io/api/project_badges/measure?project=agentic-cli&metric=coverage)](https://sonarcloud.io/summary/new_code?id=agentic-cli)

Runs AI coding agents in a sandbox on your own machine, so they only see the files you hand them. You choose what separates the agent from your machine:

- **Container** (default): a hardened Docker container with a read-only root filesystem, no root and no capabilities.
- **microVM**: a virtual machine with its own kernel, through [microsandbox](docs/microsandbox.md).

Both run the same image, built on your machine with the runtimes and packages your project needs, and read the same config.

> [!NOTE]
> agentic is pre-1.0 and under active development, so flags, config keys and behavior may change between minor releases. See [Security model](docs/security-model.md#layers) for how well each isolation layer is tested.

## ✨ Features

- **Your choice of boundary** - a hardened container, or a [microVM](docs/microsandbox.md) with its own kernel
- **Minimal mounts** - the agent sees the project, its own config directory and what you add, not the rest of your files
- **One command for every tool** - Claude Code, GitHub Copilot CLI, OpenCode, Pi, or [your own](docs/tools.md#your-own-tool)
- **Images built on your machine** - add Node.js, Java, .NET or Go with pinned versions, plus apt and aqua packages
- **Per-project config** - `.agenticrc.toml` files merge up the directory tree; namespaces keep separate image sets per project
- **Saved state** - logins, settings and sessions survive between runs; add volumes for anything else you want to keep
- **Shared plugins** - use your git [marketplaces](docs/marketplaces.md) of skills, agents and MCP servers in every tool that supports them
- **[Egress allowlist](docs/egress-proxy.md)** - the agent only reaches the hosts you allow
- **[Credential injection](docs/credential-injection.md)** (opt-in) - the agent uses API keys and registry logins it can't read
- **[Docker for the agent](docs/docker-in-docker.md)** (opt-in) - its own daemon, never the host's socket

→ [Overview](docs/overview.md): how the container and microVM differ, and why agentic exists

## 📋 Requirements

- Docker Engine 26+ (or Rancher Desktop), to build the images and run the containers
- Optional: Git, for [marketplaces](docs/marketplaces.md)
- Optional: [msb](docs/microsandbox.md#requirements) 0.7.12+ and hardware virtualization, for the microVM

## 🚀 Installation

```bash
# Linux / macOS
curl -fsSL https://raw.githubusercontent.com/dylanvgils/agentic-cli/main/install.sh | bash

# Windows (PowerShell)
Invoke-RestMethod https://raw.githubusercontent.com/dylanvgils/agentic-cli/main/install.ps1 | Invoke-Expression
```

Update later with `agentic upgrade`. See [Installation](docs/installation.md) for verification, uninstalling and building from source.

## ⚡ Quick start

```bash
agentic build claude   # build the image (once)
agentic run claude     # run it in the current directory, then trust it and sign in

agentic run --runtime microsandbox claude   # the same, in a microVM
```

See [First run](docs/first-run.md) for the trust prompt and signing in, [Shell setup](docs/shell-setup.md) to type `claude` instead of `agentic run claude`, and [Commands](docs/commands.md) for every command.

## 🔒 Security

The container is the best tested but shares the Docker host's kernel, while the microVM has its own kernel but is newer. The egress allowlist is on by default in both, credential injection and the Docker daemon are opt-in. See [Security model](docs/security-model.md) for what each layer stops.

What it doesn't protect against:

- **Credentials it can read**: the agent can read its own login token and any file you mount. Use [credential injection](docs/credential-injection.md) for API keys.
- **Workspace changes**: the agent can edit git hooks, `Makefile` and scripts that later run on your machine. Review diffs.
- **Network access**: the agent can send data to any host on the allowlist. With `--no-proxy` it reaches the whole internet, and from a container your LAN too. See [Egress proxy](docs/egress-proxy.md).

See [Leftover risk](docs/security-model.md#leftover-risk) for the full list.

## 📚 Documentation

Also published at [dylanvgils.github.io/agentic-cli](https://dylanvgils.github.io/agentic-cli/).

**Get started:** [Overview](docs/overview.md) · [Installation](docs/installation.md) · [First run](docs/first-run.md) · [Comparison](docs/comparison.md)

**Guides:** [Shell setup](docs/shell-setup.md) · [Volumes, ports and env vars](docs/volumes-and-ports.md) · [Images](docs/images.md) · [Egress proxy](docs/egress-proxy.md) · [Proxy log](docs/proxy-log.md) · [Credential injection](docs/credential-injection.md) · [Microsandbox runtime](docs/microsandbox.md) · [Docker-in-Docker](docs/docker-in-docker.md) · [Marketplaces](docs/marketplaces.md) · [Data and disk space](docs/disk-space.md) · [Recipes](docs/recipes.md)

**Reference:** [Commands](docs/commands.md) · [Configuration](docs/config.md) · [Tools](docs/tools.md) · [Volume mounts](docs/volume-mounts.md) · [Environment instructions](docs/environment-instructions.md)

**Explanation:** [Security model](docs/security-model.md)

**Contributing:** [Development](docs/development.md) · [Lifecycle](docs/lifecycle.md) · [Dockerfile DSL](docs/dockerfile-dsl.md)
