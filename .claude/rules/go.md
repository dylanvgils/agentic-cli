---
paths:
  - "**/*.go"
---
# Go style

## Layout

- Order a file like this, with a blank line between blocks:
  1. Imports, stdlib first.
  2. Consts, then vars.
  3. Types. A typed enum's consts follow its type.
  4. Per type: its constructors, then its methods, exported first.
  5. Standalone funcs, exported first.
- A func goes in the file about its subject, not next to its caller. Move it and its tests only when its subject changes.
- An untyped constant used by 2+ files or another package goes in `consts.go`, with a one-line doc comment.
- A comment you add or change is one line, max 90 characters:
  - Say what the code does. Give a reason only for a constraint the code doesn't show.
  - Rewrite an existing comment instead of extending it.
  - Write "the tool" instead of a tool's name, also in help text. Exempt: that tool's own package and command examples.
  - Never add a `TODO`: report the open question in your reply.
- The package comment of a `main` package is `// Command x ...`.

## Statements

- When a block in a func needs a comment to say what it does, move it to a func with that name.
- Put a blank line after each step in a func you add or change: a call with its error check, a loop or an `if` block.
- Put one item per line in:
  - Struct literals with 2+ fields.
  - Slice and map literals with 2+ entries.
  - Calls that wrap.
  - Exempt: a table row with at most 2 fields that fits in 120 characters.
- Never nest or chain a call that can fail or has side effects: assign it to a variable first. A call that only
  reads or converts a value may be an argument or receiver, at most two levels deep
  (`conn.SetReadDeadline(time.Now().Add(timeout))`). Exempt:
  - `template.Must(...)` in a package-level var.
  - Builder chains: the Dockerfile DSL, `platform.ToolRun`, `platform.FakeContainer` and `platform.FakeNetwork`.
- Code lines stay under 120 characters, except string literals.
- A condition with 3+ operands becomes a named bool or predicate func.
- A field chain of 3+ hops (`rc.Run.Proxy.Credentials`) used twice in a func gets a local variable.
- The same condition on a field chain in 2+ files becomes a method (`RunSpec.ProxyEnabled()`).
- Never reassign a param; bind a new local.
- Pass external commands their long flags (`--quiet`, not `-q`), if they have one.
- Command args with 3+ flags go one flag per line. Start from a variable, never `append([]string{...}, f()...)`.
- Merge two loops over one collection that skip each other's items into one loop with a branch.
- When a format changes, delete the checks and comments for the old one.

## State and dependencies

- Never add a mutable package-level var, except:
  - A Cobra command or flag var in `internal/cli`.
  - A client in `internal/cli/deps.go`.
- Never use a package-level func var as a test seam. Instead:
  - Call the func directly if it only touches temp files.
  - Otherwise inject it as a `Service` field, interface or param.
- Outside tests, create host files and dirs through a `hostfs` class (`Data`, `Private`, `Shared`); pass its `Dir()`/`File()` mode to `OpenFile` and `os.Root`.
- Ignore a `Close` error with `_ = x.Close()`, inside `defer func() { ... }()` when deferred. Tests use `//nolint:errcheck`.
