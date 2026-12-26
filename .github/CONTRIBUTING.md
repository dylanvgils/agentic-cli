# Contributing

## Setup

Go and Make are required.

```bash
make build   # compile to bin/agentic
make test    # run unit tests
make lint    # run golangci-lint
```

If you don't have Go installed, `make docker-dist` builds everything via Docker. See [Development](../docs/development.md) for integration tests and the rest of the workflow.

## Making changes

- Add tests for new code - see `.claude/rules/` for conventions
- Keep the matching `docs/` page in sync with any user-facing behaviour changes; `README.md` is an overview only

## Pull requests

PR titles must follow [Conventional Commits](https://www.conventionalcommits.org/):

```
feat: add opencode support
fix: correct mount path expansion
docs: update configuration table
```

Allowed types: `feat`, `fix`, `chore`, `docs`, `style`, `refactor`, `perf`, `test`, `build`, `ci`, `revert`.
