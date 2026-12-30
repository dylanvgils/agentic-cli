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
  && rm -rf /var/lib/apt/lists/*

##############################
# tool
##############################
FROM base AS tool

ARG CACHEBUST

RUN : "${CACHEBUST}"

ARG SKIP_INSTALL_CHECKSUM=false

SHELL ["/bin/bash", "-o", "pipefail", "-c"]

ARG HOST_UID=1000

ARG HOST_GID=1000

RUN \
  # Remove conflicting user at HOST_UID
  existing=$(getent passwd ${HOST_UID} | cut -d: -f1); \
  if [ -n "$existing" ] && [ "$existing" != "opencode" ]; then \
  userdel -r "$existing" 2>/dev/null || true; \
  fi \
  \
  # Create container user
  && groupadd -g ${HOST_GID} --non-unique opencode \
  && useradd -l -u ${HOST_UID} -g ${HOST_GID} -m -s /bin/bash --non-unique opencode

COPY --chmod=0755 <<'EOF' /usr/local/bin/entrypoint.sh
#!/usr/bin/env bash
set -euo pipefail

exec opencode "$@"
EOF

ARG OPENCODE_INSTALL_CHECKSUM=<checksums.opencode_install>

RUN \
  # Download install script
  curl -fsSL https://opencode.ai/v2/install -o /tmp/opencode_install.sh \
  \
  # Verify its checksum
  && if [ "${SKIP_INSTALL_CHECKSUM}" = "true" ]; then \
  echo "warning: skipping opencode install script checksum verification (--skip-install-checksum)" >&2; \
  else \
  echo "${OPENCODE_INSTALL_CHECKSUM}  /tmp/opencode_install.sh" | sha256sum -c --quiet - && echo "opencode install script checksum verified OK"; \
  fi \
  \
  # Run it
  && bash /tmp/opencode_install.sh --no-modify-path \
  && rm /tmp/opencode_install.sh \
  && mv /root/.opencode/bin/opencode /usr/local/bin/opencode \
  && rm -rf /root/.opencode \
  \
  # Check opencode is installed
  && command -v opencode

COPY --chmod=0755 <<'EOF' /usr/local/bin/agentic-version-opencode
#!/bin/sh
opencode --version
EOF

USER opencode

ENV TOOL_HOME=/home/opencode

ENV OPENCODE_DISABLE_AUTOUPDATE=true

WORKDIR /workspace

LABEL agentic.proxy-trust=true

ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
