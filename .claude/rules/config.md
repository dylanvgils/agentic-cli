---
paths:
  - "internal/config/**"
  - "schemas/**"
---
# Config rules

- Add a new `.agenticrc.toml` key to:
  - The merge in `internal/config/agenticrc`.
  - `schemas/agenticrc.schema.json`.
  - `agentic config` (`internal/cli/config.go`).
  - `docs/config.md`.
  - `Config.GuardedSettings` with an `Effect` if it can reach the host, the network or another project, else the unguarded list in `TestConfig_GuardedSettings`.
- A flag wins over config. Resolve that in a pure func that takes no clients:
  - For a run: `internal/config/precedence`.
  - For a build: `toolimage.BuildOptionsFor`.
