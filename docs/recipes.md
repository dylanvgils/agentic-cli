# Recipes

Worked setups for common cases.

## Java build tools

Maven and Gradle aren't in the Java image. Use the project's wrappers (`mvnw` / `gradlew`), which download the exact version the project needs.

To add a wrapper:

```bash
# Maven
mvn wrapper:wrapper

# Gradle
gradle wrapper
```

Keep the download cache in named volumes:

```bash
agentic run -v 'maven:$CONTAINER_HOME/.m2' -v 'gradle:$CONTAINER_HOME/.gradle' claude
```

Or share it with the team through `.agenticrc.toml`:

```toml
# .agenticrc.toml
[run]
mounts = [
  "maven:$CONTAINER_HOME/.m2",
  "gradle:$CONTAINER_HOME/.gradle",
]
```

Both ignore the [egress proxy](egress-proxy.md#tools-that-ignore-proxy-env-vars), so turn on its integration and allow your repositories:

```toml
[run.proxy]
integrations = ["maven"]
allowed_hosts = ["repo.maven.apache.org"]
```

## Node projects

On a Mac or Windows, give the sandbox its own `node_modules`, as yours holds binaries for your machine:

1. Add [`sandbox_dirs`](volumes-and-ports.md#sandbox-only-directories) to the project, or to a parent directory for all your Node projects:

    ```toml
    # .agenticrc.toml
    [run]
    sandbox_dirs = ["node_modules"]
    ```

2. Allow the registry in the [egress proxy](egress-proxy.md):

    ```toml
    [run.proxy]
    allowed_hosts = ["registry.npmjs.org"]
    ```

3. Install the dependencies once in the sandbox, or let the agent do it:

    ```bash
    agentic run claude -- npm ci
    ```

When the agent changes dependencies, run `npm install` on your machine too.

npm's cache is emptied after each run. To keep it, shared by every project with this line, add `mounts = ["npm:$CONTAINER_HOME/.npm"]`.

### Private npm registry

The sandbox doesn't get the login in your `~/.npmrc`. Don't mount that file, as the agent could read the token. Use [credential injection](credential-injection.md) instead, here for an Azure DevOps feed in the organization `acme`:

1. Create a personal access token with only the **Packaging: Read** scope.

2. Store it as `user:token` in base64. Any user name works:

    ```bash
    read -rs PAT   # paste the token, then press Enter
    printf 'any:%s' "$PAT" | base64 | tr -d '\n' | agentic secret set azure-npm --yes
    unset PAT
    ```

3. Create `~/.agentic-npmrc` on your machine, without the secret itself:

    ```ini
    //pkgs.dev.azure.com/acme/:_auth=${NPM_FEED_AUTH}
    ```

    If the project's `.npmrc` has `username` and `_password` lines, they win. Use the feed's full path instead:

    ```ini
    //pkgs.dev.azure.com/acme/_packaging/<feed>/npm/registry/:_auth=${NPM_FEED_AUTH}
    ```

4. Add the credential and mount the file:

    ```toml
    # .agenticrc.toml
    [run]
    sandbox_dirs = ["node_modules"]
    mounts = ["~/.agentic-npmrc:$CONTAINER_HOME/.npmrc"]

    [[run.proxy.credentials]]
    hosts = ["pkgs.dev.azure.com"]
    header = "Authorization"
    env = ["NPM_FEED_AUTH"]
    secret = "store:azure-npm"
    ```

5. Run `agentic run claude -- npm ci` and approve the settings.

6. If the run reports a blocked Azure storage host, add that exact host to `allowed_hosts`. Avoid `.blob.core.windows.net`, as anyone can create storage there.

For other registries:

- **`_authToken`** in your `~/.npmrc`: store the token as is, and use `_authToken` in step 3.
- **`_password`** doesn't work. Use `_auth` as above.
- **A token in the project's `.npmrc`** is readable by the agent. Move it to your `~/.npmrc`.

## Private Harbor registry

Let the agent pull private images with [`--dind`](docker-in-docker.md#private-registries):

1. In Harbor, create a robot account with only the **Pull** permission. If you can't, use [your own account](#with-your-own-harbor-account).

2. Store its token:

    ```bash
    agentic secret set harbor
    ```

3. Add the login, with the full user name Harbor shows:

    ```toml
    # .agenticrc.toml
    [run.dind]
    enabled = true

    [[run.proxy.credentials]]
    preset = "docker-registry"
    host = "harbor.example.com"
    username = "robot$agentic"
    secret = "store:harbor"
    ```

4. Check a pull, and approve the login when asked:

    ```bash
    agentic build claude --base docker
    agentic run claude -- docker pull harbor.example.com/<project>/<image>
    ```

A Harbor on a private IP works too, if its certificate comes from a public CA. With microsandbox, this recipe doesn't work with [`backend = "native"`](egress-proxy.md#with-microsandbox).

### With your own Harbor account

The login is [pull-only](docker-in-docker.md#private-registries), but it can read everything you can, also through Harbor's own API. Limit it to the projects the agent needs, e.g. your own and one that caches public images:

1. In Harbor, open your user profile and copy the **CLI secret**. Without single sign-on, use your password.

2. Follow the steps above with that secret and your own user name.

3. Add the projects, which also blocks the API:

    ```toml
    # .agenticrc.toml
    [[run.proxy.allowed_paths]]
    host = "harbor.example.com"
    paths = [
      "/service/token",
      "/v2/",
      "/v2/<your-project>/**",
      "/v2/<cache-project>/**",
    ]
    ```

4. Pull public images by their full name, as `docker pull golang` still goes to Docker Hub:

    ```bash
    docker pull harbor.example.com/<cache-project>/library/golang:1.27
    ```

## Per-project image set

Separate images for a Java project:

```toml
# ~/projects/java-app/.agenticrc.toml
namespace = "java-app"

[build]
bases = ["java"]
apt_packages = ["make"]

[build.versions]
java = "17"
```

`agentic build claude` then creates `java-app-claude` and leaves `agentic-claude` untouched.

## Copilot without telemetry

Copilot CLI 1.0.100 and later skip their telemetry uploads with `--disable-client-telemetry`. Pass it on every run with [`[run.args]`](config.md#runargs):

```toml
# .agenticrc.toml
[run.args]
copilot = ["--disable-client-telemetry"]
```

Run `agentic update copilot` first if your image has an older Copilot.
