---
paths:
  - "test/integration/**"
---
# Integration test rules

How to run them: `docs/development.md`.

- Start files with `//go:build integration`; put them in the package of the feature they test.
- Build runs with `platform.ToolRun`, or `proxyRun` for the standalone proxy.
- Build fixtures with `platform.FakeContainer` and `platform.FakeNetwork`.
- Proxy tests go in one of two packages:
  - `egress`: the tool env, CA trust, client access and run summary, looping over `platform.Runtimes`.
  - `proxy`: everything else, against `ServingUpstream`.
- `perf` never asserts timings.
- `TestMain` calls the `...Main` func in `platform/setup.go` that builds the images it needs.
- A helper used by 2+ packages goes in `platform`, else in `helpers_test.go`.
- Packages share one daemon and run in parallel: scope checks with `ToolRun.Containers`/`Proxy`, never count the daemon's containers.
- Only `cmd/cleanup` removes shared resources.
