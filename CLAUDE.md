# CLAUDE.md

Go CLI (`agentic`) that runs agentic coding tools in hardened containers. Dockerfiles are generated from Go (`internal/image/dockerfile`); never add a static one.

## Workflow

- Before creating a file, read the `.claude/rules/` files whose `paths` match it.
- After a Go change run `make lint` and `make test`; after a `.sh` change run `shellcheck`.
- To try a CLI change run `make build`; for an image change also `bin/agentic build`.
- New or changed code gets a test in the same change.
- A user-facing change updates its `docs/` page in the same change.
- A refactor changes no output, args, errors, log text, order or side effects.
- Write `-`, never em or en dashes.
- Commands with 3+ flags go one flag per line with `\` in docs, scripts and replies.

## Where code goes

- Layers, lowest first: `infra` < `runtime/sandbox` < `config` < `image`, `network` < `runtime` < `usecase` < `cli`.
- `depguard` in `.golangci.yml` holds the import rules: fix the import, never the rule. A new layer or import restriction gets a rule there.
- `internal/cli` only parses flags, asks for approval, calls packages and prints.
- Logic combining 2+ domain packages goes in `internal/usecase/<action>`, other logic in its domain package.
- Before adding a helper, grep `internal/`. If one does the same job, extend it; never add a second variant.

## Security guardrails

If a task needs to weaken one of these, stop and ask.

- The tool container keeps `--read-only`, `--cap-drop=ALL`, `no-new-privileges`, the host uid/gid and its isolated network. A path it must write gets its own tmpfs or volume.
- Only the DinD sidecar gets extra capabilities, unconfined AppArmor and no `no-new-privileges`; its seccomp profile is never `unconfined`.
- Never use `--privileged` or mount the host's Docker socket.
- With the proxy on, the tool's network is `--internal`.
- Hold secrets as `redact.String`; call `Reveal()` only where the value is sent.
- Build and run commands read config only through the `agentichome.Approved` from `agentichome.CheckSettings`.
