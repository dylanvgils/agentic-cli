# Volume mounts

The mounts agentic adds for every tool, and the [checks](#mount-safety) every mount passes. Each tool's own mounts are in [Tools](tools.md), and yours in [Volumes](volumes-and-ports.md#volumes).

## All tools

| Type  | Host path | Container path                      | Purpose                           |
| ----- | --------- | ----------------------------------- | --------------------------------- |
| Bind  | `$PWD`    | `/workspace`                        | The project you work on           |
| Tmpfs | -         | `/tmp` (1 GB, exec)                 | Scratch space                     |
| Tmpfs | -         | `$CONTAINER_HOME/.npm` (1 GB, exec) | npm cache, on images with Node.js |

With the [microsandbox runtime](microsandbox.md), `/tmp` and the npm cache are on the VM's own disk, discarded on exit.

## Mount safety

agentic checks every bind mount before the run, and again right before anything mounts it. It refuses:

- A mount that would expose `agentic.json`, `state.json` or the [secret store](credential-injection.md#stored-secrets), such as the agentic home or a parent like `~`.
- A path through a symlink inside the workspace, so a planted `.git -> ~/.ssh` can't be mounted. Mount the real path instead.
- A path under `/proc`, or one that can't be resolved.

Not covered: a symlink planted inside another `:rw` mount, or a path swapped for a symlink between the last check and the mount. Only something already running in the workspace, such as an agent from another run in the same project, can do the latter.
