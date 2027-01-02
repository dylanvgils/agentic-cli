# Egress proxy

The egress proxy limits which hosts a tool can reach and [logs every attempt](proxy-log.md), to keep the agent from sending data anywhere it likes. It's on by default, and can also [hold API keys](credential-injection.md) for the tool.

## Usage

```bash
agentic run claude                   # block hosts not on the allowlist
agentic run --proxy-monitor claude   # log only, don't enforce the allowlist
agentic run --no-proxy claude        # turn the proxy off
```

Allow more hosts per project, with the keys in [`[run.proxy]`](config.md#runproxy):

```toml
[run.proxy]
allowed_hosts = ["registry.npmjs.org", ".github.com"]
```

The tool has no direct internet access. agentic sets `HTTP_PROXY`/`HTTPS_PROXY` (and lowercase), plus `NODE_USE_ENV_PROXY=1` so Node 22.21+ and 24.5+ use them too. The proxy image builds on first use; `agentic proxy update` rebuilds it.

To turn the proxy off for a project, set `enabled = false`, which [opens the network](security-model.md#leftover-risk).

## Allowlist

Each tool allows its baseline hosts by default (see [Tools](tools.md)), and `allowed_hosts` adds to them. `agentic config` shows the resolved settings, apart from this baseline.

Only ports 80 and 443 are allowed. Git over SSH fails, so use HTTPS remotes.

### Monitor mode

`--proxy-monitor` (or `mode = "monitor"`) blocks only [local and private addresses](#local-and-private-addresses) and, for [pull-only registries](docker-in-docker.md#private-registries), pushes and tunnels it can't decrypt. To find what a tool needs:

1. Run with `--proxy-monitor` and use the tool as usual.
2. At the end, the run lists the hosts and paths that _would_ have been blocked.
3. Add the ones you trust to `allowed_hosts` or `allowed_paths`.
4. Run without `--proxy-monitor` again.

### Path rules

`[[run.proxy.allowed_paths]]` allows a host only on some paths, e.g. one repo on `raw.githubusercontent.com`:

```toml
[[run.proxy.allowed_paths]]
host = "raw.githubusercontent.com"
paths = [
  "/anthropics/claude-code/*/*/main/CHANGELOG.md", # refs/heads/main
  "/dylanvgils/agentic-cli/**",
]
```

A pattern matches the whole path, not the query: a literal segment exactly, `*` one segment, and a final `**` everything below, including nothing.

- A rule limits its host even when `allowed_hosts`, a wildcard or the tool's baseline allows it whole. A rule for a baseline host like `api.anthropic.com` limits the tool too.
- The proxy decrypts the host's HTTPS to read the path, with the same [CA trust](credential-injection.md#how-it-works) as credential hosts. Tools that pin certificates fail.
- Other paths get a 403, logged as `path-blocked`. So do paths an upstream may read differently: `%2F`, `%5C`, `%2E`, `%25`, `%3B`, `;`, `\`, anything outside printable ASCII (such as `é`), or a segment that is `.`, `..` or ends in a dot or space. This also blocks npm's scoped packages (`/@scope%2Fname`).
- [Credentials](credential-injection.md) are only injected on the allowed paths.

## Local and private addresses

The proxy checks the IP an allowed host resolves to, also in monitor mode, so a DNS record can't point it at your machine or network. A refused attempt gets a 403 and is logged as `blocked-address`.

- **Always refused**: loopback, link-local (incl. the `169.254.169.254` cloud metadata address), unspecified, multicast and reserved (`240/4`) addresses, Teredo, SIIT and local-use NAT64 addresses, and the AWS, Azure and Alibaba metadata endpoints.
- **Refused unless the host is listed exactly**: private ranges (`10/8`, `172.16/12`, `192.168/16`, `100.64/10`, `192.0.0/24`, `198.18/15`, `fc00::/7`). A wildcard isn't enough, so list e.g. `"artifactory.corp.example"`.

## Tools that ignore proxy env vars

Some tools need a literal `host:port` in their own config. Use `agentic-proxy:3128`, which is the same on every run. Don't point a tool at an external corporate proxy, as that traffic skips the allowlist.

agentic configures Maven and Gradle for you when you list them in `integrations`, or for one run with `--proxy-integration maven,gradle`:

```toml
[run.proxy]
integrations = ["maven", "gradle"]
allowed_hosts = ["repo.maven.apache.org"]
```

Also allow the other hosts your build downloads from, such as the Gradle wrapper and plugin portal; monitor mode lists them.

- **Maven** needs the `java` base and Maven 3.9+, directly or through `mvnw`. Your `~/.m2/settings.xml` and `MAVEN_ARGS` still apply.
- **Gradle** works through `gradlew` and the daemon. Set daemon memory with `org.gradle.jvmargs` in `gradle.properties`, as `GRADLE_OPTS` is [reserved](volumes-and-ports.md#environment-variables).

## With microsandbox

With the [microsandbox runtime](microsandbox.md), agentic-proxy enforces the allowlist too. Set `backend = "native"` (or `--proxy-backend native`) to use msb's own network rules instead, for example when your Docker context is on another machine. Docker runs always use agentic-proxy.

|                                                                   | agentic-proxy (default)                            | msb rules                                 |
| ----------------------------------------------------------------- | -------------------------------------------------- | ----------------------------------------- |
| [Access log](proxy-log.md), summary                               | Yes                                                | No                                        |
| Monitor mode                                                      | Yes                                                | Refused                                   |
| [Path rules](#path-rules)                                         | Yes                                                | Refused                                   |
| [Credentials](credential-injection.md)                            | Injected by the proxy, so they refuse `--no-proxy` | Injected by msb, also with `--no-proxy`   |
| [Pull-only registries](docker-in-docker.md#private-registries)    | Yes                                                | Refused: needs `push = true`              |
| Proxy env vars, [integrations](#tools-that-ignore-proxy-env-vars) | Yes, with a per-run token                          | Not set, not needed                       |
| Reachable                                                         | Only the proxy, no DNS                             | DNS and allowed hosts on ports 80 and 443 |

- **agentic-proxy** runs on your local Docker (a run with a Docker context on another machine is refused) on a random `127.0.0.1` port. Anyone who can read the run's environment can use the proxy token while the run lasts. With `--dind`, pulls, builds and containers in the VM go through the proxy, except under [`run -- <cmd>`](commands.md#running-a-command) without a `docker-registry` credential.
- **msb rules** inspect all HTTPS, so the tool must trust msb's CA (curl, git, Bun and Java do) and tools that pin certificates fail. Internal hosts that resolve to a private address aren't reachable. `allowed_hosts` entries must be hostnames.

## Limits

- The proxy filters by host and path, not content: data can still go to any allowed host.
- See [Leftover risk](security-model.md#leftover-risk) for domain fronting and DNS leaks on other engines.
