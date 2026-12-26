---
paths:
  - "internal/runtime/**"
  - "internal/usecase/run/**"
---
# Runtime and run rules

## RunSpec

- `sandbox.RunSpec` says what a run gets, never how. Each runtime keeps its args, sidecar names, aliases, env wiring and host log paths private.
- Run env shared by the runtimes goes in `runtime/sandbox`. What an image bakes in, and the proxy sidecar's alias and port, go in `internal/image`.
- A setting a runtime can't honor gets a `Features` field and an entry in `featureRules`.
- Read `Capabilities()`, never compare runtime names; VM wording comes from `Boundary`.

## Mounts

- Tool volumes come only from `newMountSet`.
- Parse a mount once, with `sandbox.ParseMount` or `ParseUserMount` for user mounts; runtimes only render it.
- Runners recheck mounts right before starting a process that mounts them, nowhere else.
- Mount strings use `$TOOL_HOME`, `~`, `$HOME` or `$PWD` on the left (host), `$CONTAINER_HOME` on the right.

## Runners

- A runtime's run steps go in `internal/usecase/run/<runtime>.go`, with a case in `Service.runner`.
- `Check` refuses a request before any prompt, `Run` runs it, `DryRun` prints what `Run` would run.
- Keep Docker's `StartSidecars`, `RunTool` and `StopSidecars` separate, for the mount rechecks.

## Clients

- Every Docker call is a `*docker.Client` method that does one operation; the caller decides what the result means.
- The DinD container's lifecycle goes in `internal/runtime/docker/dind.go`, not `runtime/dind`.
