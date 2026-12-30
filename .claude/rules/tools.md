---
paths:
  - "internal/image/tools/**"
  - "internal/image/toolimage/**"
  - "internal/image/sidecars/**"
  - "internal/image/versions/**"
  - "internal/image/layers/**"
  - "internal/image/buildsteps/**"
---
# Tool, layer and Dockerfile rules

After adding any of these, regenerate the golden files (`.claude/rules/tests.md`). "Silent" means no test catches a miss.

## New tool

- Package `internal/image/tools/<name>` with `New(installChecksum string) tools.Tool`. Template: `claude`.
- The spec holds only data, never a func value. Mounts come from `tools.StateMount` or `sandbox.VolumeMount`, with `$CONTAINER_HOME` in container paths.
- Its scripts and `testdata/` go in its package, `//go:embed`ed. With marketplace support, its `marketplaces.sh` holds only what is specific to the tool.
- Add it to:
  - `builtin.Tools()`.
  - `internal/image/versions/checksums.json` and `.github/scripts/verify-script-checksums.sh`, as `<name>_install`.
  - The tool enums in `schemas/agenticrc.schema.json` and `schemas/agentic.schema.json` (silent); the marketplace enum only if it supports them (silent).
  - `docs/tools.md`, as a section (silent).
  - The presets table in `docs/credential-injection.md` (silent).
  - The tool lists in `README.md` and `docs/overview.md` (silent).

## New runtime layer

- File `internal/image/layers/<name>.go` with `<name>Layer(version string) Layer`, scripts next to it. Template: `golang.go`, or `java.go` with entrypoint blocks.
- Add it to:
  - `layers/consts.go`, as `<Name>Name`.
  - `layers.Builtin()`.
  - `internal/image/versions/versions.json`.
  - `reservedToolNames` in `internal/config/agenticrc/tool.go`.
  - `build.bases` and `build.versions` in `schemas/agenticrc.schema.json`.
  - `build.bases` in `schemas/agentic-tool.schema.json` (silent).
  - `customManagers` in `.github/renovate.json`, so its version is updated (silent).
  - `docs/config.md`, `docs/images.md`, `docs/tools.md`, `docs/overview.md` and `README.md` (silent).
- Never add a `--<name>` flag or completion; they are derived.

## New sidecar or helper image

- File `internal/image/sidecars/<name>.go` with `Generate<Name>Dockerfile` and a golden test, consts in `consts.go`, scripts next to it.
- `internal/runtime/docker` builds it. If a run starts it, `internal/usecase/sidecar` ensures it exists.
- Add it to:
  - `cleanGlobalImages` in `internal/usecase/clean/clean.go` (silent).
  - `reservedToolNames` in `internal/config/agenticrc/tool.go`.

## Dockerfile steps

- Install steps use `df.Run{Blocks: ...}`, version check scripts `buildsteps.VersionCheckScript`.
- One `df.Block` per phase (such as "download and verify"); unrelated commands get their own block.
- A multi-line command is several `Lines`; `Chain: true` joins them with `&&`.
- Add `buildsteps.PipefailShell()` before a pipeline.

## Embedded scripts

- Entrypoint and heredoc shell of 2+ lines goes in a `.sh` file next to the Go file that uses it, `//go:embed`ed. `df.Run` commands stay in Go.
- Render it with `buildsteps.RenderScript`/`ScriptBlock`. Pass a `<script>Vars` struct, or `nil` without template values.
- Test it with `buildsteps/scripttest`.
- Use template values only under Variables, assigned to lowercase vars.
