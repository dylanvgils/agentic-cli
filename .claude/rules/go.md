---
paths:
  - "**/*.go"
---
# Go style

## Layout

- Order a file like this, with a blank line between blocks and exported names first:
  1. Imports, stdlib first.
  2. Consts, then vars.
  3. Types, each after the types it uses.
  4. Per type: its constructor, then its methods.
  5. Standalone funcs.
- A func goes in the file about its subject, not next to its caller. Move it and its tests only when its subject changes.
- A constant used by 2+ files or another package goes in `consts.go`; a typed enum stays with its type.
- A comment you add or change is one line, max 90 characters:
  - Say what the code does. Give a reason only for a constraint the code doesn't show.
  - Rewrite an existing comment instead of extending it.
- Package comments: `// Command x ...` for `main`, else `// Package x ...`.

## Statements

- Put one item per line in:
  - Struct literals with 2+ fields.
  - Slice and map literals with 2+ entries.
  - Calls that wrap.
- Never nest or chain calls (`f(g(x))`, `a.B().C()`): assign each step to a variable.
  - Exempt: type conversions, `append(args, f()...)` and the Dockerfile DSL's `.Add(...)`.
- Code lines stay under 120 characters, except string literals.
- A condition with 3+ operands becomes a named bool or predicate func.
- A field chain of 3+ hops (`rc.Run.Proxy.Credentials`) used twice in a func gets a local variable. Used in several files, it gets a method (`RunSpec.ProxyEnabled()`).
- Never reassign a param that a later line still reads as the original; bind a new local.
- Command args with 3+ flags go one flag per line. Start from a variable, never `append([]string{...}, f()...)`.
- Loop over a collection once per func: use one loop with a branch, never two that skip each other's items.
- When a format changes, delete the checks and comments for the old one.

## State and dependencies

- Package-level state is only the clients in `internal/cli/deps.go` and the `iostreams`/`logging` defaults.
- Never use a package-level func var as a test seam, and remove an existing one when you change its code. Instead:
  - Call the func directly if it only touches temp files.
  - Otherwise inject it as a `Service` field, interface or param.
- Create host files and dirs through a `hostfs` class (`Data`, `Private`, `Shared`); pass its `Dir()`/`File()` mode to `OpenFile` and `os.Root`.
- Ignored `Close` errors: `//nolint:errcheck` in tests, `defer func() { _ = x.Close() }()` elsewhere.
- Any other `//nolint` gives a reason.
