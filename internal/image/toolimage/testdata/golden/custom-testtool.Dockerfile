##############################
# base
##############################
ARG DEBIAN_VERSION=<versions.debian>
FROM debian:${DEBIAN_VERSION} AS base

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

ARG NODE_VERSION=<versions.node>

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
# tool
##############################
FROM node AS tool

ARG CACHEBUST

RUN : "${CACHEBUST}"

ARG SKIP_INSTALL_CHECKSUM=false

SHELL ["/bin/bash", "-o", "pipefail", "-c"]

ARG HOST_UID=1000

ARG HOST_GID=1000

RUN \
  # Remove conflicting user at HOST_UID
  existing=$(getent passwd ${HOST_UID} | cut -d: -f1); \
  if [ -n "$existing" ] && [ "$existing" != "testtool" ]; then \
  userdel -r "$existing" 2>/dev/null || true; \
  fi \
  \
  # Create container user
  && groupadd -g ${HOST_GID} --non-unique testtool \
  && useradd -l -u ${HOST_UID} -g ${HOST_GID} -m -s /bin/bash --non-unique testtool

RUN apt-get update -yq \
  && apt-get install -yq --no-install-recommends \
  ripgrep \
  && rm -rf /var/lib/apt/lists/*

COPY --chmod=0755 <<'EOF' /usr/local/bin/entrypoint.sh
#!/usr/bin/env bash
set -euo pipefail

exec testtool "$@"
EOF

USER testtool

ENV PATH=/home/testtool/.local/bin:${PATH}

ARG TESTTOOL_INSTALL_CHECKSUM=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

RUN \
  # Download install script
  curl -fsSL https://example.test/install.sh -o /tmp/testtool_install.sh \
  \
  # Verify its checksum
  && if [ "${SKIP_INSTALL_CHECKSUM}" = "true" ]; then \
  echo "warning: skipping testtool install script checksum verification (--skip-install-checksum)" >&2; \
  else \
  echo "${TESTTOOL_INSTALL_CHECKSUM}  /tmp/testtool_install.sh" | sha256sum -c --quiet - && echo "testtool install script checksum verified OK"; \
  fi \
  \
  # Run it
  && bash /tmp/testtool_install.sh --quiet 'two words' '$HOME' \
  && rm /tmp/testtool_install.sh \
  && rm -rf $HOME/.cache \
  \
  # Check testtool is installed
  && command -v testtool

COPY --chmod=0755 <<'EOF' /usr/local/bin/agentic-version-testtool
#!/bin/sh
testtool --version
EOF

RUN mkdir -p /home/testtool/.testtool

ENV TOOL_HOME=/home/testtool

ENV TESTTOOL_NO_UPDATE=1

WORKDIR /workspace

LABEL agentic.proxy-trust=true

ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
