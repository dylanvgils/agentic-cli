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

## Node projects

On a Mac or Windows, `npm` and `vite` can fail in the sandbox because `node_modules` holds binaries for your machine. Give the sandbox its own:

1. Add [`sandbox_dirs`](volumes-and-ports.md#sandbox-only-directories) to the project, or to a parent directory to cover all your Node projects:

   ```toml
   # .agenticrc.toml
   [run]
   sandbox_dirs = ["node_modules"]
   ```

2. With [`--proxy`](egress-proxy.md), also allow the registry:

   ```toml
   [run.proxy]
   allowed_hosts = ["registry.npmjs.org"]
   ```

3. Install the dependencies once in the sandbox, or let the agent do it:

   ```bash
   agentic run claude -- npm ci
   ```

When the agent changes dependencies, run `npm install` on your machine too.

npm's download cache is emptied after each run. To keep it, add `mounts = ["npm:$CONTAINER_HOME/.npm"]` under `[run]`. Projects using the same volume name share the cache.

### Private npm registry

The sandbox sees the project's `.npmrc`, but not the login in your `~/.npmrc`. Don't mount that file: the agent could read the token. Use [credential injection](credential-injection.md) instead. For an Azure DevOps feed in the organization `acme`:

1. Create a personal access token with only the **Packaging: Read** scope.

2. Store it as `user:token` in base64, which is what npm sends. Azure ignores the user name:

   ```bash
   read -rs PAT   # paste the token, then press Enter
   printf 'any:%s' "$PAT" | base64 | tr -d '\n' | agentic secret set azure-npm --yes
   unset PAT
   ```

3. Create `~/.agentic-npmrc` on your machine. It holds no secret, only the name of the variable:

   ```ini
   //pkgs.dev.azure.com/acme/:_auth=${NPM_FEED_AUTH}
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

5. Run `agentic run claude -- npm ci` and approve the settings. This turns the [proxy](egress-proxy.md) on. Azure can redirect downloads to a storage host: if the run reports a blocked one, add that exact host to `allowed_hosts`. Avoid `.blob.core.windows.net`, as anyone can create storage there.

For other registries:

- **Token login** (`_authToken` in your `~/.npmrc`): store the token as is, and use `_authToken` in step 3.
- **`_password`** doesn't work: npm decodes it, which breaks the placeholder. Use `_auth` as above.
- **A token in the project's own `.npmrc`** is readable by the agent. Move it to your `~/.npmrc`.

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
