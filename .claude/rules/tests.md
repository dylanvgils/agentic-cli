---
paths:
  - "**/*_test.go"
---
# Test rules

- Test only the func's own responsibility. If it calls a helper, one case shows that; never repeat the helper's cases.
- Merge subtests that check effects of the same call.
- Name tests `TestFunc`/`TestType_Method`, or `Test_func`/`Test_type_method` for unexported ones.
- 2+ cases go in `t.Run` with lowercase sentence names; a single case stays flat.
- Subtests that differ only in data become a table: `for _, tc := range []struct{...}`.
- Mark `// Arrange`, `// Act`, `// Assert`, with a blank line between them:
  - Act is one call with its result assigned; build its subject and inputs in Arrange.
  - Shared setup in a parent test gets no marker.
  - `// Act + Assert` is only for `assert.Panics`, `PanicsWithValue` and `NotPanics`.
- Assert with `Equal`/`EqualError`; `Contains` only for output the test doesn't control.
- Helpers used by 2+ test files go in `helpers_test.go` and clean up with `t.Cleanup`; stubs are named `stub...`.
- Fake runtime clients with `dockertest.Fake` and `microsandboxtest.Fake`, in `internal/cli` with `stubDocker`. A newly used client method gets a `<Method>Fn` field there.
- Stub default streams only through `iostreamstest`; for a `*logging.Logger` param use `logging.New(iostreams.New(...))` over buffers.
- Golden files never change in a refactor. For an intended change, regenerate and review the diff:

  ```bash
  go test ./internal/image/toolimage ./internal/image/sidecars -update
  go test ./internal/usecase/run -run Test_Service_buildInstructions -update
  ```
