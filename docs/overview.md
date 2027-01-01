# Overview

Agentic runs AI coding agents (Claude Code, GitHub Copilot CLI, OpenCode, Pi, or [your own](tools.md#your-own-tool)) in a sandbox on your own machine. The agent sees only your project, its own config directory and the mounts you add. The sandbox is a container or a microVM, and is removed when the agent exits.

## Container or microVM

Pick one per run with `--runtime`, or per project with [`runtime`](config.md#run). Both run the same image and read the same config.

|                        | Container (default)                                           | microVM                                                                   |
| ---------------------- | ------------------------------------------------------------- | ------------------------------------------------------------------------- |
| **Runs on**            | Docker                                                        | [microsandbox](microsandbox.md) (`msb`)                                   |
| **Boundary**           | The Docker host's kernel, shared with other containers        | Its own kernel                                                            |
| **Inside**             | Non-root, read-only root filesystem, no capabilities          | Non-root, writable root filesystem that's discarded on exit               |
| **Network by default** | Hosts on the allowlist, which agentic-proxy enforces and logs | The same, or through [msb's own rules](egress-proxy.md#with-microsandbox) |
| **With `--no-proxy`**  | The internet, your LAN and the Docker host                    | The internet, not your LAN or the host                                    |
| **With `--dind`**      | A rootless Docker daemon in a sidecar                         | A Docker daemon in the VM, through which the agent can become root there  |
| **Needs**              | Docker                                                        | Docker for the images and the proxy, msb and hardware virtualization      |
| **Maturity**           | Well tested                                                   | Newer, see [Layers](security-model.md#layers)                             |

Start with the container. Use the microVM when a kernel exploit in the sandbox must not reach your machine.

## What you get

- **Your choice of boundary** - a hardened container, or a [microVM](microsandbox.md) with its own kernel
- **Minimal mounts** - the agent sees the project, its own config directory and what you add, not the rest of your files
- **One command for every tool** - Claude Code, GitHub Copilot CLI, OpenCode, Pi, or [your own](tools.md#your-own-tool)
- **Images built on your machine** - add Node.js, Java, .NET or Go with pinned versions, plus apt and aqua packages
- **Per-project config** - `.agenticrc.toml` files merge up the directory tree; namespaces keep separate image sets per project
- **Saved state** - logins, settings and sessions survive between runs; add volumes for anything else you want to keep
- **Shared plugins** - use your git [marketplaces](marketplaces.md) of skills, agents and MCP servers in every tool that supports them
- **[Egress allowlist](egress-proxy.md)** - the agent only reaches the hosts you allow
- **[Credential injection](credential-injection.md)** (opt-in) - the agent uses API keys and registry logins it can't read
- **[Docker for the agent](docker-in-docker.md)** (opt-in) - its own daemon, never the host's socket

See [Security model](security-model.md) for what each layer stops, and [Comparison](comparison.md) for Docker Sandboxes.

## Motivation

Coding agents are at their best when you let them work on their own, but they do that with the same permissions as you. Guard rails help, yet in the end you're trusting the agent to stay away from everything it was never meant to see. That's a lot of trust to give a tool you may only want to try out.

With agentic you don't have to, because the agent runs in a sandbox that holds only the files you give it. Whether a container is enough for that or you'd rather have a microVM depends on the project, so agentic lets you choose.

A sandbox only helps if you actually use it, so it shouldn't get in your way. That's why every tool is built, updated and run with the same few commands, and each project's settings are picked up automatically.

Agentic is also a side project, and my way of learning how to build and work with AI-assisted tooling.
