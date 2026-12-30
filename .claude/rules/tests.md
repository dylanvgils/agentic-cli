---
paths:
  - "**/*_test.go"
  - "**/testdata/**"
---
# Test rules

- Test only the func's own responsibility. If it calls a helper, one case shows that; never repeat the helper's cases.
- Merge subtests that check effects of the same call.
- Name tests `TestFunc` or `TestType_Method`. Unexported funcs and methods get `Test_func` or `Test_Type_method`.
- 2+ cases go in `t.Run` with lowercase sentence names; a single case stays flat.
- Subtests that differ only in data become a table: `for _, tc := range []struct{...}`.
- Mark `// Arrange`, `// Act`, `// Assert`, with a blank line between them:
  - Act is one call, its results assigned; build its subject and inputs in Arrange.
  - Shared setup in a parent test gets no marker.
  - `// Act + Assert` is only for asserts that run the call themselves (`assert.Panics`, `assert.Eventually`).
- Compare whole values: `Equal`, not several `Contains`; `EqualError`, not `ErrorContains`. Use `Contains` only for output the test doesn't control.
- Use dummy values: `*.example.test` hosts, `test-secret`, `/example/...` paths. Use a real host, token or key format only when the code under test checks for it.
- Helpers used by 2+ test files go in `helpers_test.go`. Helpers clean up with `t.Cleanup`.
- Name fake types `fake...`, and funcs that replace a dependency `stub...`.
- Fake runtime clients with `dockertest.Fake` and `microsandboxtest.Fake`, in `internal/cli` with `stubDocker`. A newly used client method gets a `<Method>Fn` field there.
- Stub default streams only through `iostreamstest`.
- Never edit a golden file by hand. After an intended output change, regenerate and review the diff:

  ```bash
  go test ./internal/image/toolimage ./internal/image/sidecars -update
  go test ./internal/usecase/run -run Test_Service_buildInstructions -update
  ```
