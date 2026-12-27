---
paths:
  - "internal/cli/**/*.go"
  - "internal/usecase/**/*.go"
  - "internal/runtime/**/*.go"
  - "internal/config/**/*.go"
  - "internal/infra/**/*.go"
---
# Output and error rules

- Data goes to stdout with `iostreams.Print`/`Printf`/`Println`, messages to stderr with `logging`.
- What a command prints depends on its kind:
  - An action on several items: one `Info` summary, then `Step`/`Detail` per item.
    A `Step` is the item's name, plus a note in parentheses if needed: `claude (in use, kept)`.
  - An action on a single object: one `Info`; `Detail` only for progress.
  - A display command: `Info` only when there is nothing to show.
  - `agentic run`, or anything before another command's output: only `Info`, `Warn` and `Prompt`, each with at most one `Detail` hint.
- Use the `f` variant only with format args.
- Never put `\n` in text for `iostreams` or `logging`; print a blank line with `iostreams.Println()` or `logging.Blank()`.
- Call the package funcs where the IO happens. The only exceptions:
  - Take a `*logging.Logger` or `*iostreams.Streams` for separate streams (a TUI, concurrent runs).
  - Take an `io.Writer` for a buffer, pipe or table.
- Use `iostreams.Default().Out`/`.Err` only for tables, subprocesses and Cobra.
- Color comes only from `Streams.OutStyle`/`ErrStyle`.
- A command that asks before it removes or overwrites something:
  - Gets its skip flag, always `--yes`, from `addYesFlag`.
  - Asks through a `ttyPrompter` method from `newConfirmPrompter`, only when there is something to do.
  - On "n", prints one `Info` saying what was kept and exits 0.
  - Without a terminal or `--yes`, returns an error that names `--yes`.
  - If the question covers only a part of the work, does the rest and marks that part's step `(kept)`.
- Dry runs print with `sandbox.PrintDryRun`/`PrintDryRunText` from a separate `DryRun` func. Only the cli checks the flag.
- If an error stops the operation, return it and don't log it.
- If the operation continues after an error, log it with `Warn` and don't return it. Exempt: best-effort cleanup, which ignores it with `_ =`.
- Log files go in a dir from `logging.Dir`; a run passes its ID.
- Cobra `init()` order: `AddCommand`, own flags, shared flag helpers.
