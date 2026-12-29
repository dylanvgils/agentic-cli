##############################
# dockerd
##############################
FROM agentic-claude AS dockerd

USER root

RUN apt-get update -yq \
  && apt-get install -yq --no-install-recommends \
  "docker-ce=$(dpkg-query --show --showformat='${Version}' docker-ce-cli)" \
  containerd.io \
  iptables \
  busybox \
  && rm -rf /var/lib/apt/lists/*

RUN \
  # Give the tool user's primary group the socket, so dockerd needs no flags
  printf '{"group": "%s"}\n' "$(id -g claude)" > /etc/docker/daemon.json

COPY --chmod=0755 <<'EOF' /usr/local/bin/agentic-dockerd-init
#!/bin/sh

# --- Main ---

# msb passes the init its own args, so start dockerd without them
dockerd &
pid=$!

# Pass any shutdown signal msb may send (e.g. SIGRTMIN+4, which dockerd ignores) on as SIGTERM
trap 'kill "$pid"' TERM INT PWR $(seq 34 64)

# wait returns on each signal and reaps orphans too
while kill -0 "$pid" 2>/dev/null; do wait; done

# msb waits for the guest to power off; PID 1 exiting would panic the kernel instead
exec busybox poweroff -f
EOF

COPY --chmod=0755 <<'EOF' /usr/local/bin/agentic-dockerd-entrypoint
#!/usr/bin/env bash
set -euo pipefail

# --- Variables ---

# Prefixed, as a plain name would overwrite the same env var of the user
agentic_entrypoint=/usr/local/bin/entrypoint.sh
agentic_host_alias=host.microsandbox.internal
agentic_config_dir=/tmp/agentic-docker
agentic_dockerd_timeout=60
agentic_config="${AGENTIC_DOCKER_CONFIG:-}"
agentic_skip_entrypoint="${AGENTIC_SKIP_ENTRYPOINT:-}"

# --- Functions ---

warn() {
  local message="$1"
  echo "warning: $message" >&2
}

# Prints the host's IPv4 address
find_host_ip() {
  getent ahostsv4 "$agentic_host_alias" |
    awk 'NR == 1 { print $1 }'
}

# Prints HTTPS_PROXY for inner containers, which can't resolve the host alias
find_proxy() {
  local proxy="${HTTPS_PROXY:-}"
  if [[ "$proxy" != *"@$agentic_host_alias:"* ]]; then
    echo "$proxy"
    return
  fi

  local host_ip
  host_ip="$(find_host_ip || true)"
  if [[ -z "$host_ip" ]]; then
    warn "can't resolve $agentic_host_alias, so inner containers get no proxy"
    return
  fi

  echo "${proxy/@$agentic_host_alias:/@$host_ip:}"
}

# Prints config $1 with proxy $2 for inner containers and builds
add_proxy() {
  local json="$1"
  local proxy="$2"
  local no_proxy="${NO_PROXY:-}"

  jq --arg proxy "$proxy" --arg no_proxy "$no_proxy" '
    .proxies.default = {
      httpProxy: $proxy,
      httpsProxy: $proxy,
      noProxy: $no_proxy
    }
  ' <<< "$json"
}

# Writes the docker CLI's config with the run's registry logins and proxy $1
write_config() {
  local proxy="$1"
  local json="{}"

  if [[ -n "$agentic_config" ]]; then
    json="$(base64 -d <<< "$agentic_config")"
  fi

  if [[ -n "$proxy" ]]; then
    json="$(add_proxy "$json" "$proxy")"
  fi

  install -d -m 0700 "$agentic_config_dir"
  echo "$json" > "$agentic_config_dir/config.json"
}

# Waits until dockerd answers, as the VM starts it in the background
wait_for_dockerd() {
  local deadline=$((SECONDS + agentic_dockerd_timeout))
  until timeout 10 docker version > /dev/null 2>&1; do
    if ((SECONDS >= deadline)); then
      warn "dockerd didn't answer within $agentic_dockerd_timeout seconds"
      return
    fi
    sleep 0.2
  done
}

# --- Main ---

# Keeps them out of the tool
unset AGENTIC_DOCKER_CONFIG AGENTIC_SKIP_ENTRYPOINT

agentic_proxy="$(find_proxy)"
if [[ -n "$agentic_config" || -n "$agentic_proxy" ]]; then
  write_config "$agentic_proxy"
  export DOCKER_CONFIG="$agentic_config_dir"
fi

if [[ -n "$agentic_skip_entrypoint" ]]; then
  wait_for_dockerd
  exec "$@"
fi

exec "$agentic_entrypoint" "$@"
EOF

COPY --chmod=0755 <<'EOF' /usr/local/bin/agentic-version-dockerd
#!/bin/sh
dockerd --version
EOF

USER claude

ENTRYPOINT ["/usr/local/bin/agentic-dockerd-entrypoint"]
