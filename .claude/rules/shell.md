---
paths:
  - "**/*.sh"
---
# Shell script rules

Template: `internal/image/tools/claude/marketplaces.sh`.

- Small, well-named functions; `# Main` only loops and calls them.
- One step per line: `if` blocks, no `&& ... || continue` chains. `cmd || warn "..."` is fine.
- A pipeline gets its own function, one command per line.
- Comments are one short line.
