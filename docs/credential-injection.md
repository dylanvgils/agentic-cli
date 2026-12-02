# Credential injection

Credential injection keeps API keys out of the tool. The tool gets a random placeholder in the key's env var, new each run, and the [egress proxy](egress-proxy.md) swaps in the real key on HTTPS requests to the key's hosts. Use it for any static API key you'd otherwise pass with `--env` or leave in the tool's home.

## Usage

1. Save the key in a one-line file outside your projects, e.g. `~/.secrets/anthropic_key`.
2. Add an entry to `.agenticrc.toml`, with a preset or your own hosts. See [`[[run.proxy.credentials]]`](config.md#runproxycredentials) for the keys and presets.

   ```toml
   [[run.proxy.credentials]]
   preset = "anthropic"
   secret = "~/.secrets/anthropic_key"

   # ghe.com tenant
   [[run.proxy.credentials]]
   preset = "github"
   host = "acme.ghe.com"
   secret = "~/.secrets/ghe_pat"

   [[run.proxy.credentials]]
   hosts = ["api.example.com"]
   header = "Authorization"
   env = ["EXAMPLE_TOKEN"]
   secret = "~/.secrets/example_token"
   ```

3. Run the tool and approve the entry when asked. Each run prints `agentic: injecting credentials for <hosts> (<secret path>)`.

With the [microsandbox runtime](microsandbox.md), msb swaps the key in itself, unless agentic-proxy is the [backend](egress-proxy.md#with-microsandbox).

## Stored secrets

`agentic secret` keeps named secrets, such as API tokens:

```bash
agentic secret set github --expires 2027-03-01   # asks for the value without echo
agentic secret set example < ~/example-token     # or pipe it in
agentic secret list                              # alias: ls; names, backends and dates, never values
agentic secret remove github                     # alias: rm
```

- **Where**: the OS keychain (macOS Keychain, Windows Credential Manager, or the Secret Service through `secret-tool` on Linux). Where none works, such as headless Linux or WSL, the value goes to a private file in the [data directory](disk-space.md#data-directory), with a warning. `--file` picks the file on purpose.
- **Replacing**: `set` on an existing name asks first; `--yes` skips that, and is needed when the value is piped in.
- **Expiry**: `--expires` records the date the secret stops working; `list` shows it.

## How it works

- **Proxy on**: credentials turn the proxy on in enforce mode, unless monitor mode is set. Their hosts join the allowlist, limited to their [paths](egress-proxy.md#path-rules) when `allowed_paths` names them.
- **Only credential and path-limited hosts are decrypted**, with a per-run CA that can sign nothing else. They use HTTP/2 when the tool offers it, so concurrent requests share one connection, else HTTP/1.1. Other traffic stays an end-to-end encrypted tunnel, and plain HTTP is never touched.
- **Only the placeholder is swapped**, in the entry's headers (decoding `Basic` auth first). A request without it passes unchanged. Look-alike headers such as `X_Api_Key` for `X-Api-Key` are dropped.
- **Missing placeholder**: if a credential host rejects a request (401 or 403) that never sent the placeholder, the run ends with a warning and the log marks it `no-placeholder`, as the tool likely ran unauthenticated.
- **Secrets stay on the host**: read when the run starts and copied into the proxy, which is removed when the run ends. A secret inside the current directory or any mounted path is refused.
- **CA trust**: the image entrypoint adds the CA to the system bundle and points `SSL_CERT_FILE`, `CURL_CA_BUNDLE`, `GIT_SSL_CAINFO`, `REQUESTS_CA_BUNDLE` and `NODE_EXTRA_CA_CERTS` at it, covering OpenSSL, Go, curl, git, Python and Node/Bun. With the `java` base, it also adds it (and msb's CA, when msb enforces the allowlist) to a copy of the JDK trust store through `JDK_JAVA_OPTIONS`, keeping your own options; the JVM then prints `NOTE: Picked up JDK_JAVA_OPTIONS`. These vars and the entries' `env` names are [reserved](volumes-and-ports.md#environment-variables).

## Limitations

- **Static keys only**: OAuth logins (Claude subscription, Copilot device flow) keep their token in the tool home, where the agent can read it. Setting a key's env var (e.g. `ANTHROPIC_API_KEY`) switches the tool to API-key auth.
- **Headers only**: a key sent in the URL or body, or used to sign requests (e.g. AWS SigV4), can't be a placeholder.
- **git**: git over HTTPS sends no credentials, as no credential helper is set. The `github` preset covers API calls only.
- **Copilot**: the `github` preset covers the Copilot API hosts and the remote GitHub MCP server. With [`host`](config.md#runproxycredentials), it covers a `ghe.com` tenant's instead, with a PAT-shaped placeholder that secret scanners may flag.
- **Use, not theft**: the agent can't read the key but can still use it on its hosts during the run. `allowed_paths` narrows that, but a path like GitHub's `/graphql` reaches everything, so a token the provider scopes is the stronger limit.
- **Echoed keys**: the proxy swaps the key back in response headers and trailers, not in bodies. A host that echoes the request in its body hands the key to the tool.
- **CA trust gaps**: [`run -- <cmd>`](commands.md#running-a-command) and containers started through `--dind` don't trust the CA, so TLS to credential and path-limited hosts fails there.
