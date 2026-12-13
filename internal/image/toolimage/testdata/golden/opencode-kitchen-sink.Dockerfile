##############################
# base
##############################
ARG DEBIAN_VERSION=<pinned>
FROM registry.example.test/debian:<tag> AS base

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
# aqua
##############################
FROM base AS aqua

ARG AQUA_VERSION=<pinned>

ARG AQUA_CHECKSUM_AMD64=<pinned>

ARG AQUA_CHECKSUM_ARM64=<pinned>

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
    ref: v<pinned>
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
FROM base AS aqua-packages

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

ARG SKIP_INSTALL_CHECKSUM=<pinned>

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

ARG OPENCODE_INSTALL_CHECKSUM=<pinned>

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
