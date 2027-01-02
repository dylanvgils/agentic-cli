# First run

1. Build the tool's image once:

    ```bash
    agentic build claude                  # or with extra runtimes: --base node,java
    ```

2. Start it from your project directory. It's mounted as `/workspace` in the sandbox:

    ```bash
    cd ~/projects/my-app
    agentic run claude
    ```

    This uses a container. For a [microVM](microsandbox.md), add `--runtime microsandbox`.

3. Answer `y` to `trust directory ...?`. agentic mounts a trusted directory and its subdirectories writable and reads their `.agenticrc.toml`, so trust only your own projects.
4. Sign in the way the tool asks; [Tools](tools.md) lists how for each. The sandbox has no browser, so open any link it prints on your machine.

The first run also builds the image of the [egress proxy](egress-proxy.md), which takes a moment.

Non-interactive runs need `--trust-dir` instead of the prompt. To revoke trust, see [`state.json`](config.md#statejson).

The login is saved in the tool's home under `$AGENTIC_HOME/tools/<tool>`, so it survives runs and is shared by all your projects. The agent can read it: see [Credential injection](credential-injection.md#limitations).

## When something is blocked

The tool only reaches the hosts on its allowlist: its [own](tools.md) and the ones you add. The run ends with the hosts it blocked, and a line you can copy into the project's `.agenticrc.toml`:

```toml
# .agenticrc.toml
[run.proxy]
allowed_hosts = ["registry.npmjs.org"]
```

Add only hosts you trust, as the agent can send data there. If the file already has `allowed_hosts`, add them to that list, as the key can appear only once.

| You use                        | What to do                                                                                                                                                    |
| ------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| npm                            | Allow `registry.npmjs.org`                                                                                                                                    |
| pip                            | Allow `pypi.org` and `files.pythonhosted.org`                                                                                                                 |
| Go modules                     | Allow `proxy.golang.org` and `sum.golang.org`                                                                                                                 |
| Maven or Gradle                | Turn on their [integration](egress-proxy.md#tools-that-ignore-proxy-env-vars) and allow `repo.maven.apache.org`, for Gradle also the wrapper and plugin hosts |
| Git over SSH                   | Use an HTTPS remote and allow its host                                                                                                                        |
| Another model provider         | Allow its API and sign-in hosts                                                                                                                               |
| Copilot                        | Sign in once with `agentic run --no-proxy copilot`, then exit and start it without the flag                                                                   |
| `--port` with a container      | Use [microsandbox or turn the proxy off](volumes-and-ports.md#forwarding-ports)                                                                               |
| Your own `HTTP_PROXY` in `env` | Remove it or [turn the proxy off](egress-proxy.md#turning-it-off), as agentic sets these vars                                                                 |
| Docker Engine older than 26    | Upgrade it, as agentic refuses it                                                                                                                             |

Not sure what a tool needs? Use [monitor mode](egress-proxy.md#monitor-mode). To work without the proxy, see [Turning it off](egress-proxy.md#turning-it-off).

Next: [Shell setup](shell-setup.md) to type `claude` instead of `agentic run claude`, and [Commands](commands.md) for everything else.
