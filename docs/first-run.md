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

Non-interactive runs need `--trust-dir` instead of the prompt. To revoke trust, see [`state.json`](config.md#statejson).

The login is saved in the tool's home under `$AGENTIC_HOME/tools/<tool>`, so it survives runs and is shared by all your projects. The agent can read it: see [Credential injection](credential-injection.md#limitations).

## Blocked hosts

The tool only reaches its [own hosts](tools.md) and the ones you allow. The run ends with the hosts it blocked and a line that allows them. Add only the ones you trust to the project's `.agenticrc.toml`:

```toml
[run.proxy]
allowed_hosts = ["registry.npmjs.org"]
```

See [Egress proxy](egress-proxy.md) for tools that need more setup, such as Maven, and how to turn it off.

Next: [Shell setup](shell-setup.md) to type `claude` instead of `agentic run claude`, and [Commands](commands.md) for everything else.
