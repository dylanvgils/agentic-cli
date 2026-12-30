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
  apt-transport-https \
  libatomic1 \
  && rm -rf /var/lib/apt/lists/*

##############################
# docker
##############################
FROM base AS docker

ARG DOCKER_VERSION=<versions.docker>

SHELL ["/bin/bash", "-o", "pipefail", "-c"]

RUN \
  # Add Docker GPG key
  install -m 0755 -d /etc/apt/keyrings \
  && curl -fsSL "https://download.docker.com/linux/debian/gpg" -o /etc/apt/keyrings/docker.asc \
  && chmod a+r /etc/apt/keyrings/docker.asc \
  \
  # Add apt repository in deb822 format
  && printf '%s\n' \
  'Types: deb' \
  'URIs: https://download.docker.com/linux/debian' \
  "Suites: $(. /etc/os-release && echo "${VERSION_CODENAME}")" \
  'Components: stable' \
  "Architectures: $(dpkg --print-architecture)" \
  'Signed-By: /etc/apt/keyrings/docker.asc' \
  > /etc/apt/sources.list.d/docker.sources \
  && apt-get update -yq \
  \
  # Resolve the newest docker-ce-cli release matching DOCKER_VERSION
  && CLI_VERSION="$(apt-cache madison docker-ce-cli \
  | awk -v v="5:${DOCKER_VERSION}" 'index($3, v ".") == 1 || index($3, v "-") == 1 { print $3; exit }')" \
  && if [ -z "${CLI_VERSION}" ]; then \
  echo "No docker-ce-cli release found for ${DOCKER_VERSION}" >&2; \
  exit 1; \
  fi \
  \
  # Install Docker CLI and plugins and clean up
  && apt-get install -yq --no-install-recommends "docker-ce-cli=${CLI_VERSION}" docker-buildx-plugin docker-compose-plugin \
  && rm -rf /var/lib/apt/lists/*

COPY --chmod=0755 <<'EOF' /usr/local/bin/agentic-version-docker
#!/bin/sh
docker --version
EOF

##############################
# dotnet
##############################
FROM docker AS dotnet

ARG DOTNET_VERSION=<versions.dotnet>

RUN \
  # Add dotnet repository
  wget "https://packages.microsoft.com/config/debian/$(. /etc/os-release && echo ${VERSION_ID})/packages-microsoft-prod.deb" \
  && dpkg -i packages-microsoft-prod.deb \
  && rm packages-microsoft-prod.deb \
  \
  # Normalise version for apt package name
  && case "${DOTNET_VERSION}" in \
  *.*) ;; \
  *) DOTNET_VERSION="${DOTNET_VERSION}.0" ;; \
  esac \
  \
  # Install dotnet SDK and clean up
  && apt-get update -yq \
  && apt-get install -yq --no-install-recommends "dotnet-sdk-${DOTNET_VERSION}" \
  && rm -rf /var/lib/apt/lists/*

COPY --chmod=0755 <<'EOF' /usr/local/bin/agentic-version-dotnet
#!/bin/sh
dotnet --version
EOF

##############################
# go
##############################
FROM dotnet AS go

ARG GO_VERSION=<versions.go>

ARG TARGETARCH

SHELL ["/bin/bash", "-o", "pipefail", "-c"]

RUN \
  # Map Docker arch to Go arch
  case "${TARGETARCH}" in \
  amd64)  GO_ARCH=amd64  ;; \
  arm64)  GO_ARCH=arm64  ;; \
  arm)    GO_ARCH=armv6l ;; \
  *)      echo "Unsupported arch: ${TARGETARCH}" && exit 1 ;; \
  esac \
  \
  # Source os-release for PRETTY_NAME
  && . /etc/os-release \
  \
  # Fetch checksum from the official API
  && EXPECTED_SHA=$(curl -fsSL "https://go.dev/dl/?mode=json&include=all" \
  | jq -r --arg ver "go${GO_VERSION}" \
  --arg arch "${GO_ARCH}" \
  '.[].files[] | select(.version == $ver and .os == "linux" and .arch == $arch and .kind == "archive") | .sha256') \
  && echo "Installing Go ${GO_VERSION} on ${PRETTY_NAME} (${GO_ARCH})" \
  && echo "Expected SHA256: ${EXPECTED_SHA}" \
  \
  # Download and verify
  && TARBALL="go${GO_VERSION}.linux-${GO_ARCH}.tar.gz" \
  && curl -fsSL "https://go.dev/dl/${TARBALL}" -o /tmp/go.tar.gz \
  && echo "${EXPECTED_SHA}  /tmp/go.tar.gz" | sha256sum -c --quiet - \
  && echo "go archive checksum verified OK" \
  \
  # Install and clean up
  && tar -C /usr/local -xzf /tmp/go.tar.gz \
  && rm /tmp/go.tar.gz

ENV PATH=${PATH}:/usr/local/go/bin

COPY --chmod=0755 <<'EOF' /usr/local/bin/agentic-version-go
#!/bin/sh
go version
EOF

##############################
# java
##############################
FROM go AS java

ARG JAVA_VERSION=<versions.java>

SHELL ["/bin/bash", "-o", "pipefail", "-c"]

RUN \
  # Add Adoptium GPG key
  wget -qO - "https://packages.adoptium.net/artifactory/api/gpg/key/public" \
  | gpg --dearmor | tee /etc/apt/trusted.gpg.d/adoptium.gpg > /dev/null \
  \
  # Add apt repository
  && echo "deb https://packages.adoptium.net/artifactory/deb $(awk -F= '/^VERSION_CODENAME/{print$2}' /etc/os-release) main" \
  | tee /etc/apt/sources.list.d/adoptium.list \
  \
  # Install Temurin JDK and clean up
  && apt-get update -yq \
  && apt-get install -yq --no-install-recommends "temurin-${JAVA_VERSION}-jdk" \
  && rm -rf /var/lib/apt/lists/*

RUN \
  # COPY --chmod also sets the mode of parents it creates, so create them first
  mkdir -p /etc/agentic/maven

COPY --chmod=0644 <<'EOF' /etc/agentic/maven/settings.xml
<settings>
  <proxies>
    <proxy>
      <id>agentic-proxy-http</id>
      <active>true</active>
      <protocol>http</protocol>
      <host>${env.AGENTIC_MAVEN_PROXY_HOST}</host>
      <port>@AGENTIC_MAVEN_PROXY_PORT@</port>
      <username>${env.AGENTIC_MAVEN_PROXY_USER}</username>
      <password>${env.AGENTIC_MAVEN_PROXY_PASSWORD}</password>
      <nonProxyHosts>localhost|127.0.0.1</nonProxyHosts>
    </proxy>
    <proxy>
      <id>agentic-proxy-https</id>
      <active>true</active>
      <protocol>https</protocol>
      <host>${env.AGENTIC_MAVEN_PROXY_HOST}</host>
      <port>@AGENTIC_MAVEN_PROXY_PORT@</port>
      <username>${env.AGENTIC_MAVEN_PROXY_USER}</username>
      <password>${env.AGENTIC_MAVEN_PROXY_PASSWORD}</password>
      <nonProxyHosts>localhost|127.0.0.1</nonProxyHosts>
    </proxy>
  </proxies>
</settings>
EOF

COPY --chmod=0755 <<'EOF' /usr/local/bin/agentic-version-java
#!/bin/sh
java --version
EOF

##############################
# node
##############################
FROM java AS node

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

# Trust the proxy and msb CAs in Java, which ignores the PEM bundle vars

# Variables
proxy_ca="${AGENTIC_PROXY_CA:-}"
msb_ca=/.msb/tls/ca.pem
java_trust_store=/tmp/agentic-java-cacerts
java_store_password=changeit

# Functions
import_ca() {
  keytool -importcert -noprompt -keystore "$java_trust_store" -storepass "$java_store_password" "$@" > /dev/null 2>&1
}

# set -e doesn't apply inside a function called from if, so each step returns on failure
build_java_trust_store() {
  local keytool
  keytool="$(readlink -f "$(command -v keytool)")" || return 1
  cp "${keytool%/bin/keytool}/lib/security/cacerts" "$java_trust_store" || return 1
  chmod u+w "$java_trust_store" || return 1
  if [[ -n "$proxy_ca" ]]; then
    printf '%s\n' "$proxy_ca" | import_ca -alias agentic-proxy || return 1
  fi
  if [[ -f "$msb_ca" ]]; then
    import_ca -alias agentic-msb -file "$msb_ca" || return 1
  fi
}

# Main
if [[ -n "$proxy_ca" || -f "$msb_ca" ]]; then
  if build_java_trust_store; then
    java_options="-Djavax.net.ssl.trustStore=$java_trust_store -Djavax.net.ssl.trustStorePassword=$java_store_password"
    export JDK_JAVA_OPTIONS="$java_options${JDK_JAVA_OPTIONS:+ $JDK_JAVA_OPTIONS}"
  else
    echo "warning: Java won't trust the proxy CA" >&2
  fi
fi

# Render the Maven proxy settings for the maven integration

# Variables
maven_port="${AGENTIC_MAVEN_PROXY_PORT:-}"
maven_port_placeholder=@AGENTIC_MAVEN_PROXY_PORT@
maven_template=/etc/agentic/maven/settings.xml
maven_settings=/tmp/agentic-maven-settings.xml

# Main
if [[ -n "$maven_port" && -f "$maven_template" ]]; then
  sed "s/$maven_port_placeholder/$maven_port/" "$maven_template" > "$maven_settings"
  export MAVEN_ARGS="--global-settings $maven_settings${MAVEN_ARGS:+ $MAVEN_ARGS}"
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
