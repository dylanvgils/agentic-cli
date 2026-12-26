---
paths:
  - "internal/network/proxy/**"
  - "cmd/proxy/**"
---
# Proxy rules

- Every setting comes from an `AGENTIC_PROXY_*` env var. Add a new one to `consts.go`, `ConfigFromEnv` and `settingsArgs` in `internal/runtime/docker/proxy.go`.
- Log a connection attempt with `Logger.Log`, which also writes the access log. Log everything else, net/http's `ErrorLog` included, with `slog`.
- Return an error that stops the proxy; `cmd/proxy` prints it. Log one it survives with `slog.Warn`.
- A test for a speed property is a unit test here that asserts behavior, never a duration.
