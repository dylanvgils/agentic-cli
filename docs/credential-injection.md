# Credential injection

Credential injection keeps API keys out of the tool. The tool gets a random placeholder in the key's env var, new each run, and the [egress proxy](egress-proxy.md) swaps in the real key on HTTPS requests to the key's hosts. Use it for any static API key you'd otherwise pass with `--env` or leave in the tool's home.

## Usage

1. Store the key with [`agentic secret set`](#stored-secrets), or save it in a one-line file outside your projects, e.g. `~/.secrets/anthropic_key`.
2. Add an entry to `.agenticrc.toml`, with a [preset](#presets) or your own hosts. See [`[[run.proxy.credentials]]`](config.md#runproxycredentials) for the keys.

    ```toml
    [[run.proxy.credentials]]
    preset = "anthropic"
    secret = "~/.secrets/anthropic_key"

    [[run.proxy.credentials]]
    hosts = ["api.example.com"]
    header = "Authorization"
    env = ["EXAMPLE_TOKEN"]
    secret = "~/.secrets/example_token"
    ```

3. Run the tool and approve the entry when asked. Each run prints `agentic: injecting credentials for <hosts> (<secret path or store:name>)`.

With the [microsandbox runtime](microsandbox.md) and [`backend = "native"`](egress-proxy.md#with-microsandbox), msb swaps the key in itself.

## Presets

A preset sets the hosts, header and env for a known service.

| Preset                | Hosts and header                                                                                                         | Env                                                                                                     | Tools                      |
| --------------------- | ------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------- | -------------------------- |
| `anthropic`           | `api.anthropic.com`: `X-Api-Key`                                                                                         | `ANTHROPIC_API_KEY`                                                                                     | `claude`, `opencode`, `pi` |
| `openai`              | `api.openai.com`: `Authorization`                                                                                        | `OPENAI_API_KEY`                                                                                        | `opencode`, `pi`           |
| `openrouter`          | `openrouter.ai`: `Authorization`                                                                                         | `OPENROUTER_API_KEY`                                                                                    | `opencode`, `pi`           |
| `github`              | `api.github.com`, `github.com`: `Authorization`                                                                          | `GITHUB_TOKEN`, `GH_TOKEN`                                                                              | every tool                 |
| `github` with `host`  | `<host>`, `api.<host>`: `Authorization`                                                                                  | `GITHUB_TOKEN`, `GH_TOKEN`, plus `GH_HOST=<host>`                                                       | every tool                 |
| `copilot`             | `github`'s hosts plus `api.githubcopilot.com`, `api.{individual,business,enterprise}.githubcopilot.com`: `Authorization` | `GITHUB_TOKEN`, `GH_TOKEN`                                                                              | `copilot`                  |
| `copilot` with `host` | `github`'s tenant hosts plus `copilot-api.<host>`: `Authorization`                                                       | `GITHUB_TOKEN`, `GH_TOKEN`, plus `GH_HOST=<host>`                                                       | `copilot`                  |
| `docker-registry`     | `<host>`: `Authorization`                                                                                                | None: `docker` is [logged in](docker-in-docker.md#private-registries) as `username`, only with `--dind` | every tool                 |

A preset entry goes only to the tools in its Tools column, an entry without a preset to every tool. `tools = ["opencode"]` on an entry picks the tools yourself.

## Stored secrets

`agentic secret` keeps named secrets for `secret = "store:<name>"` and [`github-public`](#github-tokens):

```bash
agentic secret set github --expires 2027-03-01   # asks for the value without echo
agentic secret set github-public < ~/token       # or pipe it in
agentic secret list                              # or: ls, agentic secrets; names, backends and dates, never values
agentic secret remove github                     # alias: rm
agentic secret prune                             # every secret; --yes skips the question
```

- **Where**: the OS keychain (macOS Keychain, Windows Credential Manager, Secret Service on Linux). Without one, such as headless Linux or WSL, an unencrypted file only you can read in the [data directory](disk-space.md#data-directory), with a warning. `--file` forces the file.
- **Keychain refuses**: a locked keychain or cancelled prompt fails `set`; retry, or use `--file`.
- **Replacing**: `set` asks before replacing a secret; `--yes` skips that, and is needed when piping the value in.
- **Expiry**: with `--expires`, agentic warns from a week before that date. Nothing is blocked.
- **No re-approval**: changing a stored value doesn't change the config entry, so it isn't asked again.

### GitHub tokens

Use a [fine-grained personal access token](https://github.com/settings/personal-access-tokens/new) per use, so the agent can only do what that token allows:

| Use                                                         | Repository access        | Permissions                                                                      |
| ----------------------------------------------------------- | ------------------------ | -------------------------------------------------------------------------------- |
| Copilot (`preset = "copilot"`)                              | None needed              | Account: **Copilot Requests**                                                    |
| `gh` and the GitHub API on your repos (`preset = "github"`) | Only select repositories | Only what the task needs, e.g. **Contents** and **Pull requests** read and write |
| `agentic aqua`, `update`, `upgrade` (`github-public`)       | Public repositories      | None: any token lifts the rate limit                                             |

Set an expiry date on the token and pass the same date to `--expires`.

A host `GITHUB_TOKEN` wins over `github-public`. When GitHub rejects that token, `update` and `upgrade` warn and continue without it.

`gh auth token | agentic secret set github --yes` stores the `gh` CLI's token instead. That token is broad: it reaches every repository you can, never expires and can't be narrowed.

## How it works

- **Proxy on**: credentials turn the proxy on in enforce mode, unless monitor mode is set. Their hosts join the allowlist, limited to their [paths](egress-proxy.md#path-rules) when `allowed_paths` names them.
- **Not with msb rules**: with [`backend = "native"`](egress-proxy.md#with-microsandbox) on microsandbox, credentials don't limit the network. Add `--proxy` to turn the allowlist on.
- **Only credential and path-limited hosts are decrypted**, with a per-run CA that can sign nothing else. Other HTTPS stays an end-to-end encrypted tunnel, and plain HTTP never gets a key.
- **Only the placeholder is swapped**, in the entry's headers (decoding `Basic` auth first). A request without any credential passes unchanged.
- **Other credentials are blocked**: on a key's hosts, one in the entry's header, `Authorization` or `X-Api-Key` gets a 403, so the agent can't send data out with someone else's key. Monitor mode only logs it. The `copilot` and `docker-registry` presets and the msb rules don't check it.
- **Missing placeholder**: if a credential host rejects a request (401 or 403) that never sent the placeholder, the run ends with a warning and the log marks it `no-placeholder`, as the tool likely ran unauthenticated. The msb rules don't check this.
- **Secrets stay on the host**: read when the run starts and copied into the proxy, which is removed when the run ends. A secret inside the current directory or any mounted path is refused, as is a mount that contains or sits inside the [secret store](#stored-secrets)'s directory, or running from inside it.
- **CA trust**: agentic mounts the image's system bundle plus the CA over `/etc/ssl/certs/ca-certificates.crt` and points `SSL_CERT_FILE`, `CURL_CA_BUNDLE`, `GIT_SSL_CAINFO`, `REQUESTS_CA_BUNDLE` and `NODE_EXTRA_CA_CERTS` at it. On the `java` base, the entrypoint adds the CA (and msb's, when msb enforces the allowlist) to a copy of the JDK trust store through `JDK_JAVA_OPTIONS`, keeping your options; the JVM prints `NOTE: Picked up JDK_JAVA_OPTIONS`. These vars and the entries' `env` names are [reserved](volumes-and-ports.md#environment-variables).

## Limitations

- **Saved logins**: a tool that uses its saved login instead of the key gets a 403. Log out in the tool, or remove the entry.
- **Placeholder only**: the header may add only a scheme (`Bearer`) or a `Basic` username or short password. Your own `hosts` can't swap the key for another token.
- **Static keys only**: OAuth logins (Claude subscription, Copilot device flow) keep their token in the tool home, where the agent can read it. Setting a key's env var (e.g. `ANTHROPIC_API_KEY`) switches the tool to API-key auth.
- **Headers only**: a key sent in the URL or body, or used to sign requests (e.g. AWS SigV4), can't be a placeholder, and another credential there or in a cookie isn't blocked.
- **git**: git over HTTPS sends no credentials, as no credential helper is set. The `github` preset covers API calls only.
- **Copilot**: a run with both the `copilot` and `github` presets is refused, as `copilot` already covers GitHub. Keep only `copilot`, or set `tools` on the `github` entry to your other tools.
- **`ghe.com` tenants**: with [`host`](config.md#runproxycredentials), the `copilot` placeholder looks like a real token, so secret scanners may flag it.
- **Use, not theft**: the agent can't read the key but can still use it on its hosts during the run. `allowed_paths` narrows that, but a path like GitHub's `/graphql` reaches everything, so a token the provider scopes is the stronger limit. Short-lived tokens a registry hands out can outlive the run.
- **Echoed keys**: the proxy swaps the key back in response headers and trailers, not in bodies. A host that echoes the request in its body hands the key to the tool.
- **Registries**: `docker-registry` doesn't support Docker Hub, a token service on another host (e.g. GitLab), ports other than 443 or a private CA. A token service that only takes `POST` needs `push = true`.
- **CA trust gaps**: containers started through `--dind` don't trust the CA, nor does Java under [`run -- <cmd>`](commands.md#running-a-command), so TLS to credential and path-limited hosts fails there.
