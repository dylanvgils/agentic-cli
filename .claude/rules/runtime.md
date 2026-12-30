---
paths:
  - "internal/runtime/**"
  - "internal/usecase/run/**"
  - "internal/usecase/volumes/**"
  - "internal/config/precedence/**"
---
# Runtime and run rules

## RunSpec

- `sandbox.RunSpec` says what a run gets, never how. Each runtime keeps its args, sidecar names, aliases and env wiring private.
- Run env shared by the runtimes goes in `runtime/sandbox`.
- What an image bakes in goes in `internal/image`. So do the proxy sidecar's alias and port.
- Decide behavior from `Capabilities()`, never from the runtime name. Exempt: `Service.runner` and picking a volume store.
- Message text about the isolation (container or VM) comes from `Boundary`.

## New `Features` field

A setting that a runtime can't honor gets a field in `sandbox.Features`. Add it to:

- Each client's `Capabilities()`, or `Capabilities.WithAgenticProxy` when agentic-proxy offers it on every runtime.
- One row in `featureRules` in `internal/usecase/run/capabilities.go`. `needed` says when a run needs it; a security control also gets `relied` and `spec`.

No test catches a security control that only warns and has no `relied`; `checkSpec` then skips it.

## Mounts

- Every mount from a tool, flag or config goes through `newMountSet`. A runtime adds only its own per-run files.
- Parse a mount once, with `sandbox.ParseMount` or `ParseUserMount` for user mounts; runtimes only render it.
- Runners recheck mounts right before starting a process that mounts them, nowhere else.
- Mount strings use `$TOOL_HOME`, `~`, `$HOME` or `$PWD` on the left (host), `$CONTAINER_HOME` on the right.

## Runners

- A runtime's run steps go in `internal/usecase/run/<runtime>.go`, with a case in `Service.runner`.
- `Check` refuses a request before any prompt.
- `DryRun` prints exactly what `Run` would run.
- `Teardown` removes everything a run left behind and can run twice.
- Keep Docker's `StartSidecars`, `RunTool` and `StopSidecars` separate, for the mount rechecks.

## Clients

- Every Docker call goes through a `*docker.Client` method, never a package-level func. The caller decides what the result means.
- The DinD container's lifecycle goes in `internal/runtime/docker/dind.go`, not `runtime/dind`.
