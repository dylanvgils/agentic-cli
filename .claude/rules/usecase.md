---
paths:
  - "internal/usecase/**"
---
# Usecase rules

Template: `internal/usecase/build`.

- `deps.go` declares one interface per client with only the methods used; `deps_test.go` checks each with `var _`.
- `service.go` holds only the package comment, `Service` and `New`, plus consts only `New` uses.
- `Service` gets its clients from `New`.
- Exported entry points that need a client are `Service` methods. An unexported helper is a method only if it uses a `Service` field or method.
- A new action that first works out its targets runs in this order:
  1. `Resolve(...) (Plan, error)`.
  2. With `--dry-run`: `DryRun(plan)`, then stop.
  3. The cli prints the summary.
  4. `Apply(plan)`.
- Add `DryRun` only if there is a command or Dockerfile to print.
- Use another usecase through an interface in `deps.go`, taken in `New`; the cli builds the real one.
- Only `usecase/clean` removes images.
- An action on several targets carries on after a failure and returns an error naming the failed ones: use `logging.Failures`. A single target returns its own error.
- Get user approval through an interface or func the cli implements; never read stdin.
