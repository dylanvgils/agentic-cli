---
paths:
  - "internal/image/tool/**"
  - "internal/image/tools/**"
---
# Tools and Dockerfile DSL rules

- New tool:
  - A package `internal/image/tools/<name>` with `New(installChecksum string) tool.Tool`, with `claude` as the template; it imports only `image/tool`, `infra`, `runtime/sandbox` and `config/agenticrc` (preset names), and `buildToolStage` renders its stage.
  - Registered in `builtin.Registry()`, the only list of tools; `internal/cli/deps.go` builds it once and injects it.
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
  - Multi-line entrypoint or heredoc shell goes in `scripts/*.sh`, rendered with its own `<script>Vars` struct (listed in `Test_renderScript`). One-liners stay Go strings.
  - Sections `# --- Variables ---`/`# --- Functions ---`/`# --- Main ---`; `# Variables` etc. in entrypoint fragments. Template values only as lowercase vars under Variables.
