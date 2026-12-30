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
  if [ -n "$existing" ] && [ "$existing" != "pi" ]; then \
  userdel -r "$existing" 2>/dev/null || true; \
  fi \
  \
  # Create container user
  && groupadd -g ${HOST_GID} --non-unique pi \
  && useradd -l -u ${HOST_UID} -g ${HOST_GID} -m -s /bin/bash --non-unique pi

RUN apt-get update -yq \
  && apt-get install -yq --no-install-recommends \
  ripgrep \
  fd-find \
  && rm -rf /var/lib/apt/lists/*

COPY --chmod=0755 <<'EOF' /usr/local/bin/entrypoint.sh
#!/usr/bin/env bash
set -euo pipefail

exec pi "$@"
EOF

ARG PI_INSTALL_CHECKSUM=<checksums.pi_install>

ARG PI_CODING_AGENT_DIR=/opt/pi

RUN \
  # Download install script
  curl -fsSL https://pi.dev/install.sh -o /tmp/pi_install.sh \
  \
  # Verify its checksum
  && if [ "${SKIP_INSTALL_CHECKSUM}" = "true" ]; then \
  echo "warning: skipping pi install script checksum verification (--skip-install-checksum)" >&2; \
  else \
  echo "${PI_INSTALL_CHECKSUM}  /tmp/pi_install.sh" | sha256sum -c --quiet - && echo "pi install script checksum verified OK"; \
  fi \
  \
  # Run it
  && bash /tmp/pi_install.sh \
  && rm /tmp/pi_install.sh \
  && ln -sf /opt/pi/bin/pi /usr/local/bin/pi \
  && rm -rf /root/.npm \
  \
  # Check pi is installed
  && command -v pi

COPY --chmod=0755 <<'EOF' /usr/local/bin/agentic-version-pi
#!/bin/sh
pi --version
EOF

USER pi

RUN mkdir -p /home/pi/.pi/agent

ENV TOOL_HOME=/home/pi

ENV PI_SKIP_VERSION_CHECK=1

WORKDIR /workspace

LABEL agentic.proxy-trust=true

ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
