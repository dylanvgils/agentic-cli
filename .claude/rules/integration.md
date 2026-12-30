---
paths:
  - "test/integration/**"
---
# Integration test rules

How to run them: `docs/development.md`.

- Start files with `//go:build integration`; put them in the package of the feature they test.
- Build runs with `platform.ToolRun`, or `proxyRun` for the standalone proxy.
- Build fixtures with `platform.FakeContainer` and `platform.FakeNetwork`.
- Tests of proxy behavior go in one of two packages:
  - `egress`: the tool env, CA trust, client access and run summary. Use `forEachRuntime`, unless the test is about one runtime.
  - `proxy`: everything else, against `ServingUpstream`.
- `perf` never asserts timings.
- `TestMain` calls the `...Main` func in `platform/setup.go` that builds the images it needs.
- A shell script goes in a named func or const in `helpers_test.go`, never inline in the test.
- A helper used by 2+ packages goes in `platform`.
- Packages share one daemon and run in parallel: scope checks with `ToolRun.Containers`/`Proxy`, never count the daemon's containers.
- Only `cmd/cleanup` removes shared resources.
