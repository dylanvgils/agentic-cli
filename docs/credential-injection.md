# Credential injection

`[[run.proxy.credentials]]` keeps API keys out of the tool container. Inside it, each entry's env vars hold a random placeholder, new each run, which the tool sends like a real key. The [egress proxy](egress-proxy.md) holds the real secret and swaps it in for the placeholder on HTTPS requests to the entry's hosts. See [`[[run.proxy.credentials]]`](config.md#runproxycredentials) for the keys and presets.

## Usage

1. Save the key in a one-line file outside your projects, e.g. `~/.secrets/anthropic_key`.
2. Add an entry to `.agenticrc.toml`:

   ```toml
   [[run.proxy.credentials]]
   preset = "anthropic"
   secret = "~/.secrets/anthropic_key"
   ```

3. Run the tool and approve the entry when asked.
4. If an older image fails, run `agentic update <tool>`.

With the [microsandbox runtime](microsandbox.md), msb swaps the secret in itself, without the proxy.

## How it works

- **Proxy on**: credentials turn the proxy on in enforce mode (monitor mode still applies if set), and their hosts join the allowlist, limited to their paths when [`allowed_paths`](egress-proxy.md#path-rules) names them. Combining them with `--no-proxy` or `enabled = false` is an error.
- **Only credential hosts are decrypted**: the proxy terminates TLS only for those hosts and [path-limited hosts](egress-proxy.md#path-rules), using a per-run CA that can sign nothing else. All other traffic stays an end-to-end encrypted tunnel. Plain HTTP is never touched. Terminated hosts use HTTP/1.1, and their log entries carry `"intercepted": true`.
- **Only the placeholder is swapped**: in the entry's headers, decoding `Basic` auth first, and nowhere else. A request without the placeholder passes unchanged. Look-alike headers such as `X_Api_Key` for `X-Api-Key` are dropped.
- **Missing placeholder warning**: if an entry's host rejects a connection (401 or 403) that never sent the placeholder, the run ends with a warning, as the tool likely ran unauthenticated. Anonymous requests the host accepts, such as cloning a public repo, don't warn. The log marks it `"reason": "no-placeholder"`.
- **Secrets stay on the host**: agentic reads each secret when the run starts and copies it into the sidecar, which is removed when the run ends. A secret file inside the current directory, or inside any path mounted into the container, is refused.
- **Approval**: entries need your approval when they first appear and whenever they change, like other [guarded settings](config.md#setting-approval). Each run prints `agentic: injecting credentials for <hosts> (<secret path>)`.
- **CA trust**: the entrypoint adds the CA to the system bundle and points `SSL_CERT_FILE`, `CURL_CA_BUNDLE`, `GIT_SSL_CAINFO`, `REQUESTS_CA_BUNDLE` and `NODE_EXTRA_CA_CERTS` at it. This covers OpenSSL, Go, curl, git, Python and Node/Bun. In images with the `java` base, it also adds the CA, and msb's own CA when msb enforces the allowlist, to a copy of the JDK's trust store and points `JDK_JAVA_OPTIONS` at it, keeping your own options. The JVM then prints `NOTE: Picked up JDK_JAVA_OPTIONS` on each start. These vars, `AGENTIC_PROXY_CA`, the entries' `env` names and, with a `host` entry, `GH_HOST` can't be set with `--env`.

## Limitations

- **git**: git over HTTPS sends no credentials, as no git credential helper is set. The `github` preset covers API calls only.
- **Static keys only**: OAuth logins (Claude subscription, Copilot device flow) keep their token in the tool home. Setting a key's env var (e.g. `ANTHROPIC_API_KEY`) switches the tool to API-key auth.
- **Copilot**: injection doesn't authenticate Copilot CLI, on github.com or GHE.com, on either runtime. Copilot checks `COPILOT_GITHUB_TOKEN`, `GH_TOKEN` and `GITHUB_TOKEN` itself and ignores a value that doesn't look like a real token, without sending a request ([copilot-cli#2431](https://github.com/github/copilot-cli/issues/2431)). It falls back to its stored `/login` token. Either:
  - Type `/login` in the tool. For a GHE.com tenant, pick "GitHub Enterprise Cloud with data residency".
  - Forward a real fine-grained PAT with [`env`](usage.md#environment-variables), and no credentials entry listing that name:

    ```toml
    [run]
    env = ["COPILOT_GITHUB_TOKEN", "COPILOT_GH_HOST=acme.ghe.com"]
    ```

  The `github` preset still lists the Copilot hosts, so Copilot's requests with its own token pass the allowlist.
- **GHE.com**: set [`host`](config.md#runproxycredentials) on the `github` preset for a data-residency tenant. It covers `gh` and API calls on the tenant and sets `GH_HOST`.
- **Headers only**: a tool that sends the key in the URL or body, or signs requests with it (e.g. AWS SigV4), can't use a placeholder.
- **Use, not theft**: the agent can't read the key, but it can still make authenticated requests to the key's hosts during the run. `allowed_paths` can limit that to some paths, though a path like GitHub's `/graphql` reaches everything, so a token the provider scopes stays the stronger limit.
- **Echoed keys**: the proxy swaps the key back to the placeholder in response headers and trailers, also in the Basic-encoded form git sends, but not in bodies. A credential host that echoes the request in its body hands the key to the tool.
- **Gaps in CA trust**: `agentic run <tool> -- <cmd>` skips the entrypoint, and containers started through `--dind` use their own trust stores. TLS to credential and path-limited hosts fails in those cases.
