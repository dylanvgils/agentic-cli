# Proxy log

The [egress proxy](egress-proxy.md) logs every attempt to reach a host. A run ends with what the proxy blocked, and `agentic proxy log` shows it again later.

## What the proxy flagged

```bash
agentic proxy log                # the latest run with a proxy log
agentic proxy log 3f9a1c2e7b04   # another run, by its ID
```

The run ID is the last part of the name of the run's [log dir](disk-space.md#data-directory). The report starts with credential problems and lists the hosts of each kind by number of requests, with what to do about them:

```
run 3f9a1c2e7b04, started 2027-01-02 09:05:11, 47 requests
log: /home/you/.agentic/logs/20270102-090511-3f9a1c2e7b04/proxy.jsonl

Hosts not on the allowlist, blocked (20)
  14  http-intake.logs.example.com
   6  stats.example.com

  Add the ones you trust to [run.proxy] in .agenticrc.toml, or to the list it already has: allowed_hosts = ["http-intake.logs.example.com", "stats.example.com"]
```

It lists at most 1,000 hosts or paths per kind; the log has the rest.

## Access log

Every attempt is logged as JSON lines in `proxy.jsonl` in the run's [log dir](disk-space.md#data-directory), with `"decision"` `allow` or `deny`; very long values are cut and end in `...`. Monitor mode logs the real decision, tagged `"enforced": false` unless it blocked the request.

- `"upstream_connect_ms"` and `"dns_ms"`: a tunnel's connect and DNS time, to tell a slow upstream from a slow tool.
- `"handshake_ms"`: a decrypted tunnel's TLS handshake time with the tool.
- `"event": "close"`: a tunnel's closing line, with `"duration_ms"`, and for an undecrypted tunnel `"bytes_sent"`, `"bytes_received"` and `"closed_by"`.
- `"event": "login"`: `docker` sent a registry its [login](docker-in-docker.md#private-registries).
- `"has_authorization": true`: a refused registry request with an `Authorization` header.
- `"intercepted": true`: a decrypted host. Its tunnel is logged allowed first, then each refused request gets its own deny line.

A host that isn't on the allowlist gets a 403 and `deny`, without a reason. Other failed requests get a `"reason"`, with the cause in `"error"`:

| Reason               | Tool sees                 | When                                                                                                                         |
| -------------------- | ------------------------- | ---------------------------------------------------------------------------------------------------------------------------- |
| `upstream-failed`    | 502                       | The upstream host fails; `"error"` can name resolved IPs the tool shouldn't see.                                             |
| `proxy-failed`       | 500, or a closed tunnel   | The proxy itself fails, e.g. on a TLS handshake the tool rejects.                                                            |
| `client-closed`      | -                         | The tool hung up before the response, harmless when it races connections.                                                    |
| `no-placeholder`     | The host's 401 or 403     | The tool never sent the [placeholder](credential-injection.md#how-it-works).                                                 |
| `no-login`           | The registry's 401 or 403 | `docker` didn't send its login, normal when the host also has a `login` event.                                               |
| `foreign-credential` | 403                       | A [credential other than the placeholder](credential-injection.md#how-it-works).                                             |
| `path-blocked`       | 403                       | No [path rule](egress-proxy.md#path-rules) allows the `"path"`.                                                              |
| `pull-only`          | 405                       | A `"method"` other than a pull, or an undecrypted tunnel, to a [pull-only registry](docker-in-docker.md#private-registries). |
| `blocked-address`    | 403                       | The host resolves to a [refused address](egress-proxy.md#local-and-private-addresses).                                       |
| `sni-mismatch`       | Closed tunnel             | The tunnel's TLS server name isn't the host it asked for, or it isn't TLS (e.g. SSH through `CONNECT`).                      |
