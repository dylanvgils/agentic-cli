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
  - An action on a single object: only the `Info`.
  - A display command: no `Info`.
  - `agentic run`, or anything before another command's output: only `Info`, `Warn` and `Prompt`.
- Use the `f` variant only with format args. For a blank line use `iostreams.Println()` or `logging.Blank()`, never `\n`.
- Call the package funcs where the IO happens. The only exceptions:
  - Take a `*logging.Logger` or `*iostreams.Streams` for separate streams (a TUI, concurrent runs).
  - Take an `io.Writer` for a buffer or pipe.
- Use `iostreams.Default().Out`/`.Err` only for tables, subprocesses and Cobra.
- Color comes only from `Streams.OutStyle`/`ErrStyle`.
- Dry runs print with `sandbox.PrintDryRun`/`PrintDryRunText` in the client's `DryRun` path, never in an `if dryRun`.
- If an error stops the operation, return it and don't log it.
- If the operation continues after an error, log it with `Warn` and don't return it.
- Log files go in a dir from `logging.Dir`; a run passes its ID.
- Cobra `init()` order: `AddCommand`, own flags, shared flag helpers.
