---
paths:
  - "internal/config/**"
  - "schemas/**"
  - "internal/cli/config.go"
  - "internal/cli/approval*.go"
---
# Config rules

## New `.agenticrc.toml` key

Add it to:

- The `Config` struct, the merge and `validate.go` in `internal/config/agenticrc`.
- `schemas/agenticrc.schema.json`.
- `agentic config` (`internal/cli/config.go`).
- The key table, "Merge semantics" and "Precedence" in `docs/config.md`.
- `Config.GuardedSettings`, with an `Effect`. Only a key that gives a run no new access goes in the unguarded list of `TestConfig_GuardedSettings` instead.
- For a field inside a guarded struct: its `describe...` func in `internal/cli/approval.go`, so the user sees what they approve. No test catches a miss.

## New `agentic.json` key

Add it to:

- The `Config` struct in `internal/config/agentichome`.
- `schemas/agentic.schema.json`.
- The key table in `docs/config.md`.

## New `.agentic/tools` file key

Add it to:

- `agenticrc.Tool` and its `Validate`.
- `FromConfig` in `internal/image/tools/custom.go`.
- `schemas/agentic-tool.schema.json`. No test catches a miss.
- `toolSections` in `internal/cli/approvaltool.go`.
- "Tool file keys" in `docs/tools.md`.
