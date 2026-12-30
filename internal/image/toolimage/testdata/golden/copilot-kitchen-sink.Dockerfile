##############################
# base
##############################
ARG DEBIAN_VERSION=<versions.debian>
FROM registry.example.test/debian:${DEBIAN_VERSION} AS base

ARG APT_REFRESH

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

# Copilot's marketplace commands

# Variables
# Adding fails while a marketplace with the same name is registered
deregister_first=true

# Functions
# Prints "NAME<tab>PATH" per local marketplace, whose source is "Local: PATH"
list_local_marketplaces() {
  copilot plugin marketplace list --json 2>/dev/null |
    jq -r '.[] | select(.source | startswith("Local: ")) | [.name, (.source | ltrimstr("Local: "))] | @tsv' 2>/dev/null
}

# Prints <plugin>@<marketplace> per enabled plugin
list_enabled_plugins() {
  copilot plugin list --json 2>/dev/null |
    jq -r '.[] | select(.enabled) | "\(.name)@\(.marketplace)"' 2>/dev/null
}

tool_add_marketplace() {
  local dir="$1"
  copilot plugin marketplace add "$dir"
}

tool_remove_marketplace() {
  local name="$1"
  copilot plugin marketplace remove --force "$name"
}

tool_install_plugin() {
  local id="$1"
  copilot plugin install "$id"
}

# Sync AGENTIC_MARKETPLACES and AGENTIC_MARKETPLACE_PLUGINS with the tool, using its commands above

# Variables
marketplaces_dir="$HOME/marketplaces"

# Functions
warn() {
  local message="$1"
  echo "warning: $message" >&2
}

# Prints the path of each local marketplace
list_registered_paths() {
  list_local_marketplaces |
    cut -f2
}

# Registers marketplace $1 unless it already is
register_marketplace() {
  local name="$1"
  local dir="$marketplaces_dir/$name"

  if [[ ! -d "$dir" ]] || grep -qxF -- "$dir" <<< "$registered_paths"; then
    return
  fi
  tool_add_marketplace "$dir" || warn "failed to register marketplace $name"
  # Adding can replace a marketplace with the same manifest name
  registered_paths="$(list_registered_paths || true)"
}

# Removes marketplace $1 if its path $2 is ours and no longer mounted
deregister_if_unmounted() {
  local name="$1"
  local path="$2"
  local parent
  parent="$(dirname -- "$path")"

  if [[ -z "$name" || "$parent" != "$marketplaces_dir" || -d "$path" ]]; then
    return
  fi
  if ! tool_remove_marketplace "$name" > /dev/null; then
    warn "failed to deregister marketplace $name"
    return
  fi

  local configured_name
  configured_name="$(basename -- "$path")"
  echo "removed marketplace $configured_name and its plugins: not configured for this project" >&2
}

register_marketplaces() {
  local names name

  if [[ -z "${AGENTIC_MARKETPLACES:-}" ]]; then
    return
  fi
  registered_paths="$(list_registered_paths || true)"
  IFS=',' read -ra names <<< "$AGENTIC_MARKETPLACES"
  for name in "${names[@]}"; do
    register_marketplace "$name"
  done
}

deregister_unmounted() {
  local name path

  while IFS=$'\t' read -r name path; do
    deregister_if_unmounted "$name" "$path"
  done < <(list_local_marketplaces)
}

# Prints the manifest name of the marketplace at path $1
registered_name() {
  local wanted="$1"
  local name path

  while IFS=$'\t' read -r name path; do
    if [[ "$path" == "$wanted" ]]; then
      echo "$name"
      return
    fi
  done <<< "$local_marketplaces"
}

# Installs $1, a <marketplace>/<plugin>, unless already enabled
install_plugin() {
  local entry="$1"
  local dir="$marketplaces_dir/${entry%%/*}"
  local plugin="${entry#*/}"
  local marketplace
  marketplace="$(registered_name "$dir")"

  if [[ -z "$marketplace" ]]; then
    warn "failed to install plugin $entry: marketplace not registered, or replaced by one with the same name"
    return
  fi

  local id="$plugin@$marketplace"
  if grep -qxF -- "$id" <<< "$enabled_plugins"; then
    return
  fi
  tool_install_plugin "$id" < /dev/null >&2 || warn "failed to install plugin $entry"
}

# Main
if [[ "$deregister_first" == true ]]; then
  deregister_unmounted
  register_marketplaces
else
  register_marketplaces
  deregister_unmounted
fi

if [[ -n "${AGENTIC_MARKETPLACE_PLUGINS:-}" ]]; then
  local_marketplaces="$(list_local_marketplaces || true)"
  enabled_plugins="$(list_enabled_plugins || true)"
  IFS=',' read -ra plugin_entries <<< "$AGENTIC_MARKETPLACE_PLUGINS"
  for entry in "${plugin_entries[@]}"; do
    install_plugin "$entry"
  done
fi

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
