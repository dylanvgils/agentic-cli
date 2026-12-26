---
paths:
  - "docs/**"
  - "README.md"
  - "zensical.toml"
---
# Docs rules

- Change `README.md` only when something it mentions changes, or to index a new page.
- A new page gets a line in `docs/README.md`, the `README.md` index and the `nav` in `zensical.toml`.
- Each fact lives on one page, others link to it. Grep `docs/` before adding one.
- When behavior changes, edit the text that describes it; never append a bullet.
- Give a reason only if the user acts on it.
- Leave out internals a user can't act on. Contributor details go in `docs/development.md`.
- Only `development.md`, `dockerfile-dsl.md` and `lifecycle.md` name Go funcs or `internal/` paths.
- Max 3 sentences per paragraph. A table cell has 1, plus a link.
- Conditions are bullets, steps are numbered.
- Split pages over 1200 words by task. Exempt: `docs/config.md`.
- Align table pipes; realign the whole table when a row changes.
- Single-quote mount strings in `agentic` commands.
- Never edit the Motivation section in `docs/overview.md` unless asked.
