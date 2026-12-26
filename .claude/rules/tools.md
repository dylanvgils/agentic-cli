---
paths:
  - "internal/image/tools/**"
  - "internal/image/toolimage/**"
  - "internal/image/sidecars/**"
  - "internal/image/versions/**"
  - "internal/image/layers/**"
  - "internal/image/buildsteps/**"
---
# Tool, layer and Dockerfile DSL rules

## New tool

- Package `internal/image/tools/<name>` with `New(installChecksum string) tools.Tool`. Template: `claude`.
- The spec is data only, no funcs: `StateDirs`/`StateFiles`, `LatestVersion`, mounts from `tools.StateMount` or `sandbox.VolumeMount`.
- Its scripts and `testdata/` go in its package, `//go:embed`ed. Its `marketplaces.sh` defines only the tool's own commands.
- Add it to `builtin.Tools()`.
- Add `<name>_install` to `image/versions/checksums.json` and `.github/scripts/verify-script-checksums.sh`.

## New runtime layer

- File `internal/image/layers/<name>.go` with `<name>Layer(version string) Layer` and a `<Name>Name` const, scripts next to it. Template: `golang.go`, or `java.go` with entrypoint blocks.
- Add it to:
  - `layers.Builtin()`.
  - `image/versions/versions.json`.
  - `build.bases` and `build.versions` in `schemas/agenticrc.schema.json`.
  - `build.bases` in `schemas/agentic-tool.schema.json` (no test catches a miss).
  - `docs/config.md` and `docs/images.md`.
- Never add a `--<name>` flag or completion; they are derived.

## New sidecar or helper image

- File `internal/image/sidecars/<name>.go` with `Generate<Name>Dockerfile`, consts in `consts.go`, scripts next to it.
- `internal/runtime/docker` builds it.

## Dockerfile DSL

- Install steps use `df.Run{Blocks: ...}`, version check scripts `df.Heredoc`.
- One `df.Block` per independent command. A multi-line command is several `Lines`; `Chain: true` joins them with `&&`.
- Add `buildsteps.PipefailShell()` before a pipeline.

## Embedded scripts

- Shell of 2+ lines goes in a `.sh` file next to the Go file that uses it, `//go:embed`ed.
- Render it with `buildsteps.RenderScript`/`ScriptBlock` and its own `<script>Vars` struct.
- Test it with `buildsteps/scripttest`.
- Divide it into `# --- Variables ---`, `# --- Functions ---` and `# --- Main ---`. Entrypoint fragments use `# Variables`, `# Functions` and `# Main`.
- Use template values only under Variables, assigned to lowercase vars.
