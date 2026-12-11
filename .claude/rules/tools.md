---
paths:
  - "internal/image/tool/**"
  - "internal/image/tools/**"
  - "internal/image/script/**"
---
# Tools and Dockerfile DSL rules

- New tool:
  - A package `internal/image/tools/<name>` with `New(installChecksum string) tool.Tool` (template: `claude`); it imports `image/tool`, never `image/tools` or another tool.
  - The spec is data only, no funcs: state via `StateDirs`/`StateFiles`, the upstream version via `LatestVersion{Format, Source}`. A tool's scripts (e.g. `marketplaces.sh`) and their `testdata/` live in its package, `//go:embed`ed.
  - Listed in `builtin.Tools()`; `internal/cli/deps.go` builds the registry from it.
  - A `<name>_install` checksum entry (`checksums.json`, `verify-script-checksums.sh`); mounts with `tool.StateMount` or `sandbox.VolumeMount`.
- New runtime layer:
  - A case in `extraStage()` and names in `knownExtras`/`LayerFlagDesc` (`bases.go`).
  - A `Versions` field with defaults in `ForLayer`/`versions.json`.
  - Any base-stage apt packages in `layerPackages`.
  - No `--<name>` flag; it registers itself.
- DSL:
  - Install steps use `df.Run{Blocks: ...}`, version check scripts `df.Heredoc`.
  - One `df.Block` per logical phase; independent commands get their own block.
  - A multi-line command is several `Lines` in one block; `Chain: true` for `&&`-chained lines.
  - Pipelines need `pipefailShell` first.
  - Multi-line entrypoint or heredoc shell goes in a `.sh` file of its owner (`image/tools/scripts/` for the builder, the tool's package for a tool), rendered by `image/script` with its own `<script>Vars` struct; its owner's tests render it (`Test_renderScript` in `image/tools`), running it with `script/scripttest`. One-liners stay Go strings.
  - Sections `# --- Variables ---`/`# --- Functions ---`/`# --- Main ---`; `# Variables` etc. in entrypoint fragments. Template values only as lowercase vars under Variables.
