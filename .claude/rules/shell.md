---
paths:
  - "**/*.sh"
---
# Shell script rules

Template: `internal/image/tools/marketplaces.sh`.

- One task per function; `# Main` only loops and calls them.
- One step per line: `if` blocks, never `&& ... || continue`. `cmd || warn "..."` is allowed.
- A pipeline gets its own function, one command per line.
- A comment you add or change is one line, max 90 characters.
- Disable a `shellcheck` finding only inline, with a reason.
