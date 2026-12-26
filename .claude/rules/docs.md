---
paths:
  - "docs/**"
  - "README.md"
  - "zensical.toml"
---
# Docs rules

- Change `README.md` only when something it mentions changes.
- A new page gets a line in `docs/README.md`, the `README.md` index and the `nav` in `zensical.toml`.
- Each fact lives on one page, others link to it. Grep `docs/` before adding one.
- When behavior changes, edit the text that describes it; never append a bullet.
- Give a reason only if the user acts on it.
- Max 3 sentences per paragraph, 1 per table cell. Conditions and steps are bullets.
- Split pages over 1200 words by task.
- Align table pipes; realign the whole table when a row changes.
- Only `development.md`, `dockerfile-dsl.md` and `lifecycle.md` name Go funcs or `internal/` paths.
- Single-quote mount strings in shell examples.
- Never edit the Motivation section in `docs/overview.md` unless asked.
