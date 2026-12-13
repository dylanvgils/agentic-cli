---
paths:
  - "**/*_test.go"
  - "test/**"
---
# Test rules

- Always test new code, but only the function's own responsibility, not its helpers' logic:
  - A caller shows in one case that it uses a helper; it doesn't repeat the helper's or a lower package's cases.
  - Merge subtests that only check different effects of one code path.
- AAA with `// Arrange`, `// Act`, `// Assert` and blank lines between:
  - Any setup before the act gets `// Arrange`; shared setup at the top of the parent doesn't.
  - `// Act + Assert` only for calls like `assert.Panics`.
  - Assign the result in Act; don't call inside the assertion.
  - Build the subject and its inputs in Arrange (`svc := newTestService(...)`, `proxyLog := filepath.Join(...)`) so Act is a single call on it, never `newTestService(...).resolveTool(...)`.
- A table entry or literal that passes 120 chars goes one field per line, like any other literal.
- Name `TestFunc` / `Test_func` (`TestType_Method` / `Test_type_method` for methods). Several cases go in `t.Run` subtests with lowercase sentence names; a single case stays flat.
- Subtests that differ only in inputs and expected values go in a table (`for _, tc := range []struct{...}`) with `t.Run(tc.name, ...)` per case and AAA in the loop body. Prefer exact `Equal`/`EqualError` over several `Contains`.
- Assertions use `require` for errors and `expected, actual` order (`testifylint` enforces it).
- Shared helpers live in `helpers_test.go`, register cleanup with `t.Cleanup`, and are named `stub...` when they stub.
- Every generated Dockerfile has an expected file in `testdata/golden/` of `internal/image/toolimage` and `internal/image/sidecars`, compared through `dockerfiletest.AssertGolden`:
  - A refactor never changes them; a diff means behavior changed.
  - Only an intended output change regenerates them: `go test ./internal/image/toolimage ./internal/image/sidecars -update`, then review the diff.
  - Only values from the embedded pin files are masked, as `<versions.KEY>`/`<checksums.KEY>`; overrides and other defaults stay visible.
- Tests of code using the runtime clients use `dockertest.Fake` and `microsandboxtest.Fake` (a `<Method>Fn` field per method; a nil field succeeds). A client method a usecase starts to use gets its field there. In `internal/cli` use `stubDocker(t, &dockertest.Fake{...})`.
- IO tests stub the default streams only through `iostreamstest` (`StubIn`, `StubOut`, `StubErr`, `StubCombined`, `CaptureOut`, `CaptureErr`), never with a local copy. A `*logging.Logger` param gets `logging.New(iostreams.New(...))` over buffers.

## Integration tests

Setup and cleanup are in `docs/development.md`.

- `//go:build integration`, in the feature package under `test/integration/` (`container`, `egress`, `images`, `lifecycle`, `microsandbox`, `network`, `perf`, `proxy`).
- Runs come from the `platform.ToolRun` builder (standalone proxy runs from `proxy`'s `proxyRun`), fixtures only from the `platform.FakeContainer`/`FakeNetwork` builders.
- `egress` only tests what needs `agentic run` (tool env, CA trust, client access, run summary), looping over `platform.Runtimes`; what the proxy does on its own goes in `proxy`, against `FakeContainer.ServingUpstream`.
- `TestMain` picks the images a package needs: `platform.Main` (proxy + test tool), `SmokeMain` (every tool, listed in `smokePackages`), `RuntimesMain` (adds microsandbox when msb is there), `ProxyMain` (no agentic run).
- `perf` reports latency tables and never asserts timings; it runs only with `AGENTIC_ITEST_PERF=1` (`make bench-proxy-e2e`). A proxy speed property CI must hold is a unit test in `internal/network/proxy`, without timing thresholds.
- A helper goes in `platform` (plain `.go` files) only when several feature packages use it, else in that package's `helpers_test.go`.
- Packages run in parallel on one daemon and one msb image store:
  - A check never counts the daemon's containers; scope it to the run with `ToolRun.Containers`/`Proxy`.
  - Only `cmd/cleanup`, after every package, removes shared resources such as the msb image copies.
