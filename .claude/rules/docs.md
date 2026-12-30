---
paths:
  - "docs/**"
  - "README.md"
  - "zensical.toml"
---
# Docs rules

- Change `README.md` only when something it mentions changes, or to index a new page.
- A new page gets a line in `docs/README.md`, the `README.md` index and the `nav` in `zensical.toml`. A user page also goes in `llmstxt.sections` there.
- Each fact lives on one page, others link to it. Grep `docs/` before adding one.
- When you change the feature list in `README.md`, make the same change in `docs/overview.md`, and the other way around.
- When behavior changes, edit the text that describes it; never append a bullet.
- Give a reason only if the user acts on it.
- Write "the tool" instead of a tool's name. Exempt: behavior only that tool has, and command examples.
- Leave out internals a user can't act on. Contributor details go in `docs/development.md`.
- Only `development.md`, `dockerfile-dsl.md` and `lifecycle.md` name Go funcs or `internal/` paths.
- Max 3 sentences per paragraph. A table cell has 1, plus a link.
- Conditions are bullets, steps are numbered.
- Indent content nested in a list by 4 spaces; with less, the site ends the list.
- Callouts are `> **Label:** text`; the site doesn't render `[!NOTE]`.
- Split a page by task when `wc -w` shows over 1300 words. Exempt: `docs/config.md`.
- Align table pipes; realign the whole table when a row changes.
- Single-quote mount strings in `agentic` commands.
