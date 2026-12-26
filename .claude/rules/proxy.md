---
paths:
  - "internal/network/proxy/**"
  - "cmd/proxy/**"
---
# Proxy rules

- Every setting comes from an `AGENTIC_PROXY_*` env var.
- Log everything, net/http's `ErrorLog` included, through the `log/slog` logger on `proxy.NewLogHandler`.
- Return an error that stops the proxy; `cmd/proxy` prints it.
- A test for a speed property is a unit test here that asserts behavior, never a duration.
