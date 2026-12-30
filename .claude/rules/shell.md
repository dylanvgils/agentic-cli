---
paths:
  - "**/*.sh"
---
# Shell script rules

Templates: `internal/image/sidecars/aqua-update.sh` for a script, `internal/image/tools/marketplaces.sh` for an entrypoint fragment.

- Check a changed script:
  - In `internal/image/tools`, `layers` or `toolimage`: `go test -run shellcheck ./internal/image/toolimage`. Plain `shellcheck` fails on these.
  - Anywhere else: `shellcheck <file>`.
- Disable a finding only inline, with a reason.
- Divide a script into `# --- Variables ---`, `# --- Functions ---` and `# --- Main ---`; a fragment into `# Variables`, `# Functions` and `# Main`. Leave out empty sections.
- A script with 2+ tasks gives each its own function. Main then holds only variables, conditions, loops and calls.
- One step per line: `if` blocks, never `&& ... || continue`. A single `cmd || warn "..."` or `cmd || return 1` is allowed.
- A pipeline of 3+ commands gets its own function, one command per line.
- Use a command's long flags (`--quiet`, not `-q`), if it has one.
- Never add a `TODO`: report the open question in your reply.
- A comment you add or change is one line, max 90 characters.
