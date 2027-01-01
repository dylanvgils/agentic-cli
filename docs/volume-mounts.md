# Volume mounts

The mounts agentic adds for every tool, and the [checks](#mount-safety) the workspace and every mount pass. Each tool's own mounts are in [Tools](tools.md), and yours in [Volumes](volumes-and-ports.md#volumes).

## All tools

| Type  | Host path | Container path                      | Purpose                           |
| ----- | --------- | ----------------------------------- | --------------------------------- |
| Bind  | `$PWD`    | `/workspace`                        | The project you work on           |
| Tmpfs | -         | `/tmp` (1 GB, exec)                 | Scratch space                     |
| Tmpfs | -         | `$CONTAINER_HOME/.npm` (1 GB, exec) | npm cache, on images with Node.js |

With the [microsandbox runtime](microsandbox.md), `/tmp` and the npm cache are on the VM's own disk, discarded on exit.

## Mount safety

agentic checks the workspace and every bind mount before the run, and again right before anything mounts it.

It refuses to run in:

- `/`, your home directory or a parent of it.
- `.ssh`, `.gnupg`, `.aws`, `.azure`, `.kube`, `.docker` or `.config` in your home directory, or anything inside them.
- A system directory such as `/etc` or `/usr`, or anything inside it. Of `/var` and `/run`, only the directory itself is refused.
- A directory your own mounts can't use either, as listed below.
- A directory in `blocked_workspaces` in [`agentic.json`](config.md#agenticjson), anything inside it, or a parent of it.

Use `blocked_workspaces` for your own directories with private files. Paths are absolute or start with `~`:

```json
{
  "blocked_workspaces": ["~/private"]
}
```

To give the tool a secret, system or blocked directory, run it in a project and mount that directory with [`--volume`](volumes-and-ports.md#volumes).

It refuses these mounts:

- One of yours that contains or is inside the [agentic home](disk-space.md#data-directory), as that holds every tool's login.
- One of yours that is or holds a Docker, containerd or Podman socket, also read-only, as that gives root on your machine. Use [`--dind`](docker-in-docker.md) instead.
- A path through a symlink inside the workspace, so a planted `.git -> ~/.ssh` can't be mounted. Mount the real path instead.
- A path under `/proc`, or one that can't be resolved.

Not covered: a symlink planted inside another `:rw` mount, or a path swapped for a symlink between the last check and the mount. Only something already running in the workspace, such as an agent from another run in the same project, can do the latter.
