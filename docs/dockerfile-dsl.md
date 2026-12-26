# Dockerfile DSL

`internal/image/dockerfile` builds every image's Dockerfile from typed Go values instead of string templates. Each rendered instruction carries a comment with the Go file and line that produced it.

## Type system

Everything implements `Instruction`:

```go
type Instruction interface {
    Render() string
}
```

### Instructions

`instructions.go` defines the standard directives:

| Type         | Fields                | Renders as                                                           |
| ------------ | --------------------- | -------------------------------------------------------------------- |
| `From`       | `Image`, `As`         | `FROM image AS name`                                                 |
| `Arg`        | `Key`, `Default`      | `ARG key=default`                                                    |
| `Env`        | `Key`, `Value`        | `ENV key=value`                                                      |
| `Shell`      | `Cmd []string`        | `SHELL ["a", "b"]` (exec form)                                       |
| `User`       | `Name`                | `USER name`                                                          |
| `Workdir`    | `Path`                | `WORKDIR /path`                                                      |
| `Label`      | `Key`, `Value`        | `LABEL key=value`                                                    |
| `Entrypoint` | `Cmd []string`        | `ENTRYPOINT ["a", "b"]` (exec form)                                  |
| `Copy`       | `From`, `Src`, `Dest` | `COPY src dest` (or `COPY --from=stage src dest` when `From` is set) |

### Run

`Run` (`run.go`) has two modes:

```go
// Single pre-formatted string
Run{Command: "npm ci --omit=dev"}

// Grouped blocks, && joined; each block can carry an optional shell comment
Run{Blocks: []Block{
    {Lines: []string{"apt-get update -yq"}},
    {Lines: []string{"apt-get install -yq --no-install-recommends", "curl", "wget"}},
    {Lines: []string{"rm -rf /var/lib/apt/lists/*"}},
}}
```

The `Blocks` form renders as:

```dockerfile
RUN apt-get update -yq \
  && apt-get install -yq --no-install-recommends \
  curl \
  wget \
  && rm -rf /var/lib/apt/lists/*
```

Add a `Comment` to a block to insert a shell comment before its lines:

```go
{Comment: "Create container user", Lines: []string{"useradd -m claude"}}
```

Set `Chain: true` on a block to join its lines with `&&`.

### Heredoc

`Heredoc` (`heredoc.go`) writes a file with BuildKit's `COPY --chmod=<mode> <<'EOF'`. `Mode` defaults to `0755`; use `Blocks` instead of `Lines` for commented sections:

```go
Heredoc{
    Dest:  "/usr/local/bin/entrypoint.sh",
    Lines: []string{"#!/usr/bin/env bash", "set -euo pipefail", `exec claude "$@"`},
}
```

Renders as:

```dockerfile
COPY --chmod=0755 <<'EOF' /usr/local/bin/entrypoint.sh
#!/usr/bin/env bash
set -euo pipefail
exec claude "$@"
EOF
```

### Located

`Located` (`located.go`) wraps an `Instruction` with a comment naming its Go `file:line`. `StageBuilder.Add()` adds it for you. For a human-readable note, use a `Block`'s `Comment`.

## Stage and File

`Stage` holds one FROM block; `File` collects stages into a complete Dockerfile:

```go
type Stage struct {
    GlobalArgs   []Arg         // ARG directives placed before FROM, used in the image spec
    From         From
    Instructions []Instruction
}

type File struct {
    Stages []Stage
}
```

`File.Render()` emits each stage with a `######` section divider and the stage name, global args before FROM, then instructions separated by blank lines.

## Builder API

`StageBuilder` builds a `Stage`. `Add()` takes one instruction or several:

```go
// Single instruction
Add(df.Env{Key: "DEBIAN_FRONTEND", Value: "noninteractive"})

// Multiple instructions in one call (share the same source location)
Add(df.Arg{Key: "HOST_UID", Default: "1000"}, df.Arg{Key: "HOST_GID", Default: "1000"})

// Spread a slice returned by a helper
Add(createContainerUser("claude")...)
```

Full example:

```go
stage := df.NewStage(df.From{Image: "debian:${DEBIAN_VERSION}", As: "base"}).
    AddGlobalArg(df.Arg{Key: "DEBIAN_VERSION", Default: "13-slim"}).
    Add(df.Env{Key: "DEBIAN_FRONTEND", Value: "noninteractive"}).
    Add(df.Run{Blocks: []df.Block{
        {Lines: []string{"apt-get update -yq"}},
        {Lines: []string{"apt-get install -yq --no-install-recommends", "curl", "wget", "git"}},
        {Lines: []string{"rm -rf /var/lib/apt/lists/*"}},
    }}).
    Build()
```

Partial rendered output:

```dockerfile
##############################
# base
##############################
ARG DEBIAN_VERSION=13-slim
FROM debian:${DEBIAN_VERSION} AS base

# internal/image/layers/base.go:40
ENV DEBIAN_FRONTEND=noninteractive

# internal/image/layers/base.go:41
RUN apt-get update -yq \
  && apt-get install -yq --no-install-recommends \
  curl \
  wget \
  git \
  && rm -rf /var/lib/apt/lists/*
```

## Multi-stage composition

Each extra layer (`internal/image/layers/<name>.go`) has a `Stage` func that returns a `df.Stage` built FROM the previous one:

```go
func nodeStage(prevStage, ver, nvmVersion, nvmChecksum string) df.Stage {
    return df.NewStage(df.From{Image: prevStage, As: NodeName}).
        // ...
        Build()
}
```

A tool doesn't build its own stage: its `tools.Build` (set in `internal/image/tools/<name>`) lists its install script, packages, env and home dirs, and `buildToolStage` (`internal/image/toolimage/stage.go`) renders the shared stage from it. `internal/image/toolimage/generate.go` chains the stages (base, extras from `layers.Builtin()`, aqua packages, custom installs, tool) and renders the `File`.
