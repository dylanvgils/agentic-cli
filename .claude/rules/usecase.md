---
paths:
  - "internal/usecase/**"
---
# Usecase rules

Template: `internal/usecase/build`.

- `deps.go` declares one interface per client with only the methods used; `deps_test.go` checks each with `var _`.
- `Service` gets its clients from `New`, plus `home string` if it touches the data dir.
- Exported entry points that need a client are `Service` methods. An unexported helper is a method only if it calls a client.
- An action command, except `prune` and `volume rm`, runs in three steps:
  1. `Resolve(...) (Plan, error)`.
  2. The cli prints the summary.
  3. `DryRun(plan)` or `Apply(plan)`.
- Add `DryRun` only if there is a command or Dockerfile to print.
- Use another usecase through an interface in `deps.go`, taken in `New`. Never build its `Service` or embed its `Docker`.
- Get user approval through an interface or func the cli implements; never read stdin.
