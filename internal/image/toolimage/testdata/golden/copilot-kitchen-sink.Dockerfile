##############################
# base
##############################
ARG DEBIAN_VERSION=<versions.debian>
FROM registry.example.test/debian:${DEBIAN_VERSION} AS base

ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update -yq \
  && apt-get install -yq --no-install-recommends \
  curl \
  wget \
  git \
  gpg \
  ca-certificates \
  tzdata \
  jq \
  python3 \
  libatomic1 \
  && rm -rf /var/lib/apt/lists/*

##############################
# node
##############################
FROM base AS node

ARG NODE_VERSION=22

ARG NVM_VERSION=<versions.nvm>

ARG NVM_CHECKSUM=<checksums.nvm>

ENV NVM_DIR=/usr/local/nvm

SHELL ["/bin/bash", "-o", "pipefail", "-c"]

RUN mkdir -p "$NVM_DIR" \
  \
  # Download, verify and install NVM
  && curl -fsSL "https://raw.githubusercontent.com/nvm-sh/nvm/v${NVM_VERSION}/install.sh" -o /tmp/nvm_install.sh \
  && echo "${NVM_CHECKSUM}  /tmp/nvm_install.sh" | sha256sum -c --quiet - \
  && echo "nvm install script checksum verified OK" \
  && NVM_DIR="$NVM_DIR" bash /tmp/nvm_install.sh \
  && rm /tmp/nvm_install.sh \
  \
  # Install Node.js and symlink to /usr/local/bin
  && . "$NVM_DIR/nvm.sh" \
  && nvm install "${NODE_VERSION}" \
  && nvm alias default "${NODE_VERSION}" \
  && NODE_BIN="$(nvm which default | xargs dirname)" \
  && ln -sf "$NODE_BIN/node" /usr/local/bin/node \
  && ln -sf "$NODE_BIN/npm"  /usr/local/bin/npm \
  && ln -sf "$NODE_BIN/npx"  /usr/local/bin/npx \
  && nvm cache clear

COPY --chmod=0755 <<'EOF' /usr/local/bin/agentic-version-node
#!/bin/sh
node --version
EOF

##############################
# aqua
##############################
FROM base AS aqua

ARG AQUA_VERSION=<versions.aqua>

ARG AQUA_CHECKSUM_AMD64=<checksums.aqua_amd64>

ARG AQUA_CHECKSUM_ARM64=<checksums.aqua_arm64>

ARG TARGETARCH

SHELL ["/bin/bash", "-o", "pipefail", "-c"]

RUN \
  # Pick the pinned checksum for this arch
  case "${TARGETARCH}" in \
  amd64)  AQUA_SHA="${AQUA_CHECKSUM_AMD64}" ;; \
  arm64)  AQUA_SHA="${AQUA_CHECKSUM_ARM64}" ;; \
  *)      echo "Unsupported arch: ${TARGETARCH}" && exit 1 ;; \
  esac \
  \
  # Download, verify and install aqua
  && curl -fsSL "https://github.com/aquaproj/aqua/releases/download/v${AQUA_VERSION}/aqua_linux_${TARGETARCH}.tar.gz" -o /tmp/aqua.tar.gz \
  && echo "${AQUA_SHA}  /tmp/aqua.tar.gz" | sha256sum -c --quiet - \
  && echo "aqua archive checksum verified OK" \
  && tar -C /usr/local/bin -xzf /tmp/aqua.tar.gz aqua \
  && rm /tmp/aqua.tar.gz

ENV AQUA_ROOT_DIR=/opt/aqua

COPY --chmod=0644 <<'EOF' /opt/aqua-config/aqua.yaml
checksum:
  enabled: true
registries:
  - type: standard
    ref: v<versions.aqua_registry>
packages:
  - name: cli/cli@v2.0.0
EOF

WORKDIR /opt/aqua-config

RUN \
  # Install the packages and copy their binaries out of aqua's shims
  aqua cp -o /out

##############################
# aqua-packages
##############################
FROM node AS aqua-packages

COPY --from=aqua /out/ /usr/local/bin/

##############################
# custom-installs
##############################
FROM aqua-packages AS custom-installs

SHELL ["/bin/bash", "-o", "pipefail", "-c"]

RUN \
  # example
  echo example

##############################
# tool
##############################
FROM custom-installs AS tool

ARG CACHEBUST

RUN : "${CACHEBUST}"

ARG SKIP_INSTALL_CHECKSUM=false

SHELL ["/bin/bash", "-o", "pipefail", "-c"]

ARG HOST_UID=1000

ARG HOST_GID=1000

RUN \
  # Remove conflicting user at HOST_UID
  existing=$(getent passwd ${HOST_UID} | cut -d: -f1); \
  if [ -n "$existing" ] && [ "$existing" != "copilot" ]; then \
  userdel -r "$existing" 2>/dev/null || true; \
  fi \
  \
  # Create container user
  && groupadd -g ${HOST_GID} --non-unique copilot \
  && useradd -l -u ${HOST_UID} -g ${HOST_GID} -m -s /bin/bash --non-unique copilot

COPY --chmod=0755 <<'EOF' /usr/local/bin/entrypoint.sh
#!/usr/bin/env bash
set -euo pipefail

# Sync AGENTIC_MARKETPLACES with Copilot's registered marketplaces

# Variables
marketplaces_dir="$HOME/marketplaces"

# Functions
# Prints "NAME<tab>PATH" per local marketplace. copilot plugin marketplace list has no --json output, so this parses
# its "NAME (Local: PATH)" lines. Fragile: the text format is not a stable contract, so simplify (or drop the
# path-matching) once copilot ships machine-readable list output.
list_local_marketplaces() {
  copilot plugin marketplace list 2>/dev/null | awk '
    i = index($0, " (Local: ") {
      name = substr($0, 1, i - 1); sub(/^.*[ \t]/, "", name)
      loc = substr($0, i + 9); sub(/\)$/, "", loc)
      print name "\t" loc
    }'
}

# Main
# Register AGENTIC_MARKETPLACES into Copilot
# Not idempotent, so skip marketplaces already registered (e.g. from a previous run against the same persisted
# $HOME/.copilot mount). Matched by local path rather than name, since copilot derives its name from the manifest.
if [[ -n "${AGENTIC_MARKETPLACES:-}" ]]; then
  registered_locs="$(list_local_marketplaces | cut -f2)"
  IFS=',' read -ra marketplace_names <<< "$AGENTIC_MARKETPLACES"
  for name in "${marketplace_names[@]}"; do
    dir="$marketplaces_dir/$name"
    [[ -d "$dir" ]] || continue
    grep -qxF "$dir" <<< "$registered_locs" && continue
    copilot plugin marketplace add "$dir" || echo "warning: failed to register marketplace $name" >&2
  done
fi

# Deregister marketplaces this container no longer mounts, e.g. removed from .agenticrc.toml
while IFS=$'\t' read -r name loc; do
  [[ -n "$name" && "$(dirname -- "$loc")" == "$marketplaces_dir" && ! -d "$loc" ]] || continue
  copilot plugin marketplace remove --force "$name" || echo "warning: failed to deregister marketplace $name" >&2
done < <(list_local_marketplaces)

exec copilot "$@"
EOF

ARG COPILOT_INSTALL_CHECKSUM=<checksums.copilot_install>

RUN \
  # Download install script
  curl -fsSL https://gh.io/copilot-install -o /tmp/copilot_install.sh \
  \
  # Verify its checksum
  && if [ "${SKIP_INSTALL_CHECKSUM}" = "true" ]; then \
  echo "warning: skipping copilot install script checksum verification (--skip-install-checksum)" >&2; \
  else \
  echo "${COPILOT_INSTALL_CHECKSUM}  /tmp/copilot_install.sh" | sha256sum -c --quiet - && echo "copilot install script checksum verified OK"; \
  fi \
  \
  # Run it
  && bash /tmp/copilot_install.sh \
  && rm /tmp/copilot_install.sh \
  \
  # Check copilot is installed
  && command -v copilot

COPY --chmod=0755 <<'EOF' /usr/local/bin/agentic-version-copilot
#!/bin/sh
copilot --version
EOF

USER copilot

RUN mkdir -p /home/copilot/.copilot

ENV TOOL_HOME=/home/copilot

ENV COPILOT_AUTO_UPDATE=false

WORKDIR /workspace

LABEL agentic.proxy-trust=true

ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
