# Installation

Runs on Linux and macOS (x86_64, arm64) and Windows (x86_64), with Docker Engine 26+ or Rancher Desktop; other engines are untested. [Marketplaces](marketplaces.md) also need Git. The microVM runtime has its own [requirements](microsandbox.md#requirements).

```bash
# Linux / macOS
curl -fsSL https://raw.githubusercontent.com/dylanvgils/agentic-cli/main/install.sh | bash

# Windows (PowerShell)
Invoke-RestMethod https://raw.githubusercontent.com/dylanvgils/agentic-cli/main/install.ps1 | Invoke-Expression
```

Or from a clone:

```bash
git clone https://github.com/dylanvgils/agentic-cli.git
cd agentic-cli
./install.sh        # Linux / macOS
.\install.ps1       # Windows (PowerShell)
```

The installer fetches the latest release for your platform and verifies its checksum, and its signature if [cosign](#verifying-a-release) is installed. On Linux and macOS, the checksum needs `sha256sum` or `shasum`; without either, the install stops.

> **Windows:** if running scripts is disabled, set the execution policy for your user:
>
> ```powershell
> Set-ExecutionPolicy -Scope CurrentUser -ExecutionPolicy RemoteSigned
> ```
>
> Or bypass it once:
>
> ```powershell
> powershell -ExecutionPolicy Bypass -File .\install.ps1
> ```

On Linux/macOS the binary goes to `~/.local/bin`. Add it to your PATH if needed:

```bash
export PATH="$HOME/.local/bin:$PATH"
```

On Windows the installer adds it to your user PATH; restart your terminal.

## Verifying a release

Releases from v0.53.0 on sign `checksums.txt` (covering the archives and SBOMs) with [cosign](https://docs.sigstore.dev/cosign/system_config/installation/) keyless signing. With cosign installed, the install scripts and `agentic upgrade` verify it and fail on a missing signature; without it, they print a tip and check only the checksum. To verify by hand:

1. Download `checksums.txt` and `checksums.txt.sigstore.json` from the release, plus the archive you want.
2. Verify the signature:

    ```bash
    cosign verify-blob \
      --bundle checksums.txt.sigstore.json \
      --certificate-identity https://github.com/dylanvgils/agentic-cli/.github/workflows/nightly-release.yml@refs/heads/main \
      --certificate-oidc-issuer https://token.actions.githubusercontent.com \
      checksums.txt
    ```

3. Check the archive against the signed checksums:

    ```bash
    sha256sum --check --ignore-missing checksums.txt    # or: shasum -a 256 --check ...
    ```

## Uninstalling

1. Remove the images, named volumes and stored secrets, as the installer doesn't:

    ```bash
    agentic clean --all
    agentic volume remove --all
    agentic secret prune
    ```

2. Remove the binary, and answer `y` to remove the [data directory](disk-space.md#data-directory) too:

    ```bash
    # Linux / macOS
    curl -fsSL https://raw.githubusercontent.com/dylanvgils/agentic-cli/main/install.sh | bash -s -- --remove

    # Windows (PowerShell)
    & ([scriptblock]::Create((Invoke-RestMethod https://raw.githubusercontent.com/dylanvgils/agentic-cli/main/install.ps1))) -Remove
    ```

    Or from a clone:

    ```bash
    ./install.sh --remove    # Linux / macOS
    .\install.ps1 -Remove    # Windows (PowerShell)
    ```

## Updating

```bash
agentic upgrade                    # update to latest
agentic upgrade --force            # reinstall even if already up to date
agentic upgrade --version v1.2.0   # install a specific release
```

agentic also checks for a new release once a day and offers to upgrade. A [GitHub token](credential-injection.md#github-tokens) avoids rate limits.

## Building from source

From a clone, built with Docker. On an Intel Mac, use `make install` instead.

```bash
./install.sh --from-source    # Linux / macOS
.\install.ps1 -FromSource     # Windows (PowerShell)
```

Or, with Go installed:

```bash
make install        # builds and installs to ~/.local/bin/agentic
make uninstall      # removes the binary
```
