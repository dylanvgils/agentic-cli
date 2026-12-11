---
paths:
  - "internal/image/tools/**"
  - "internal/image/toolimage/**"
  - "internal/image/sidecars/**"
  - "internal/image/versions/**"
  - "internal/image/layers/**"
  - "internal/image/script/**"
---
# Tools and Dockerfile DSL rules

- New tool:
  - A package `internal/image/tools/<name>` with `New(installChecksum string) tools.Tool` (template: `claude`); it imports `image/tools`, never `image/toolimage` or another tool.
  - The spec is data only, no funcs: state via `StateDirs`/`StateFiles`, the upstream version via `LatestVersion{Format, Source}`. A tool's scripts (e.g. `marketplaces.sh`) and their `testdata/` live in its package, `//go:embed`ed.
  - Listed in `builtin.Tools()`; `internal/cli/deps.go` builds the registry from it.
  - A `<name>_install` checksum entry (`image/versions/checksums.json`, `verify-script-checksums.sh`); mounts with `tools.StateMount` or `sandbox.VolumeMount`.
- New runtime layer:
  - A file `internal/image/layers/<name>.go` with a `<name>Layer(version string) Layer` and a `<Name>Name` const (template: `golang.go`, or `java.go` for entrypoint blocks).
  - Its stage, title, base-stage apt packages and entrypoint blocks are `Layer` fields; its scripts sit next to it.
  - Listed in `layers.Builtin()`, with its default in `image/versions/versions.json` and its name in the schema's `build.bases` and `build.versions` (`TestBuiltin_matchSchema`).
  - No `--<name>` flag or completion; they come from the set.
- DSL:
  - Install steps use `df.Run{Blocks: ...}`, version check scripts `df.Heredoc`.
  - One `df.Block` per logical phase; independent commands get their own block.
  - A multi-line command is several `Lines` in one block; `Chain: true` for `&&`-chained lines.
  - Pipelines need `layers.PipefailShell()` first.
  - Multi-line entrypoint or heredoc shell goes in a `.sh` file of its owner (`image/toolimage/scripts/` for the builder, `image/sidecars` for a sidecar image, `image/layers` for a layer, the tool's package for a tool), rendered by `image/script` with its own `<script>Vars` struct; its owner's tests render it (`Test_renderScript` in `image/toolimage`), running it with `script/scripttest`. One-liners stay Go strings.
  - Sections `# --- Variables ---`/`# --- Functions ---`/`# --- Main ---`; `# Variables` etc. in entrypoint fragments. Template values only as lowercase vars under Variables.
