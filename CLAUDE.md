# CLAUDE.md

Go CLI (`agentic`) that runs agentic coding tools in hardened containers or microVMs. Dockerfiles are generated from Go (`internal/image/dockerfile`); never add a static one.

## Workflow

- Before creating a file, read the `.claude/rules/` files whose `paths` match it.
- After a Go or embedded script change run `make lint` and `make test`.
- To try a CLI change run `make build`; for an image change also `bin/agentic build <tool>`.
- New or changed code gets a test in the same change.
- A user-facing change updates its `docs/` page in the same change.
- A refactor changes no output, args, errors, log text, order or side effects.
- Write `-`, never em or en dashes.
- Commands with 3+ flags go one flag per line with `\` in docs, scripts, the Makefile and replies.

## Where code goes

- A package imports only lower layers, and `image` and `network` never import each other. Lowest first: `infra` < `runtime/sandbox` < `config` < `image`, `network` < `runtime` < `usecase` < `cli`.
- `depguard` in `.golangci.yml` enforces the import rules: fix the import, never the rule. A new layer or import restriction gets a rule there.
- `internal/cli` only parses flags, asks for approval, calls packages and prints.
- Logic that needs 2+ of `config`, `image`, `network` and `runtime` goes in `internal/usecase/<what-it-does>`, unless a rule names another place. Never add a package per command or use `*cobra.Command` there.
- A scalar flag wins over config; a list flag adds to it. Resolve this without clients: for a run in `internal/config/precedence`, for a build or update in `internal/image/toolimage/buildoptions.go`.
- Before adding a helper, grep `internal/`. Reuse or extend one that does the same job; never add a second variant.

## Security guardrails

If a task needs to weaken one of these, stop and ask.

- The tool container keeps `--read-only`, `--cap-drop=ALL`, `no-new-privileges`, the host uid/gid and its isolated network. A path it must write gets its own tmpfs or volume.
- Only the DinD sidecar gets extra capabilities, unconfined AppArmor and no `no-new-privileges`; its seccomp profile is never `unconfined`.
- The volume `chown` helper gets only `CHOWN`.
- A helper container starts from `hardenedRunArgs`. Only version detection uses `helperRunArgs`, as tools may write at startup.
- Never use `--privileged` or mount the host's Docker socket.
- With the proxy on, the tool's Docker network is `--internal`.
- Hold secrets as `redact.String`; call `Reveal()` only where the value is validated or sent.
- Build and run act only on the config in the `agentichome.Approved` from `agentichome.CheckSettings`. Before approval, read config only to refuse a request or to show it.
