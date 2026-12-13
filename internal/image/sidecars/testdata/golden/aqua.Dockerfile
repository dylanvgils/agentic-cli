##############################
# base
##############################
ARG DEBIAN_VERSION=<versions.debian>
FROM debian:${DEBIAN_VERSION} AS base

ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update -yq \
  && apt-get install -yq --no-install-recommends \
  ca-certificates \
  curl \
  && rm -rf /var/lib/apt/lists/*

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

ENV HOME=/tmp/aqua

ENV AQUA_ROOT_DIR=/tmp/aqua/root

ENV AQUA_LOG_LEVEL=warn

COPY --chmod=0755 <<'EOF' /usr/local/bin/agentic-aqua-run
#!/bin/sh
set -eu

# --- Main ---

# The first stdin line is the GitHub token, empty without one; the rest is aqua.yaml
token=''
IFS= read -r token || true
if [ -n "$token" ]; then
  GITHUB_TOKEN=$token
  export GITHUB_TOKEN
fi

# Runs aqua with the script's args on that aqua.yaml; aqua's log only on failure
cat > aqua.yaml
if ! aqua "$@" > out.txt 2> aqua.log; then
  cat aqua.log
  exit 1
fi
cat out.txt
EOF

COPY --chmod=0755 <<'EOF' /usr/local/bin/agentic-aqua-update
#!/bin/sh
set -eu

# --- Variables ---

log_marker='--- agentic: aqua log ---'

# --- Main ---

# The first stdin line is the GitHub token, empty without one; the rest is aqua.yaml
token=''
IFS= read -r token || true
if [ -n "$token" ]; then
  GITHUB_TOKEN=$token
  export GITHUB_TOKEN
fi

# Bumps the packages of that aqua.yaml and prints it, then aqua's log
cat > aqua.yaml
if ! aqua update --only-package > update.log 2>&1; then
  cat update.log
  exit 1
fi
cat aqua.yaml
echo "$log_marker"
cat update.log
EOF

WORKDIR /tmp/aqua
