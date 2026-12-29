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

entrypoint=/usr/local/bin/entrypoint.sh
host_alias=host.microsandbox.internal
config_dir=/tmp/agentic-docker
config="${AGENTIC_DOCKER_CONFIG:-}"
skip_entrypoint="${AGENTIC_SKIP_ENTRYPOINT:-}"

# --- Functions ---

warn() {
  local message="$1"
  echo "warning: $message" >&2
}

# Prints the host's IPv4 address
find_host_ip() {
  getent ahostsv4 "$host_alias" |
    awk 'NR == 1 { print $1 }'
}

# Prints config $1 with the host's IP, as inner containers can't resolve its alias
resolve_proxy() {
  local json="$1"
  local host_ip
  host_ip="$(find_host_ip || true)"

  if [[ -z "$host_ip" ]]; then
    warn "can't resolve $host_alias, so inner containers get no proxy"
    jq 'del(.proxies)' <<< "$json"
    return
  fi

  echo "${json//@$host_alias:/@$host_ip:}"
}

# Writes the docker CLI's config with the run's proxy and registry logins
write_config() {
  local json
  json="$(base64 -d <<< "$config")"

  if [[ "$json" == *"@$host_alias:"* ]]; then
    json="$(resolve_proxy "$json")"
  fi

  install -d -m 0700 "$config_dir"
  echo "$json" > "$config_dir/config.json"
}

# --- Main ---

# Keeps them out of the tool
unset AGENTIC_DOCKER_CONFIG AGENTIC_SKIP_ENTRYPOINT

if [[ -n "$config" ]]; then
  write_config
  export DOCKER_CONFIG="$config_dir"
fi

if [[ -n "$skip_entrypoint" ]]; then
  exec "$@"
fi

exec "$entrypoint" "$@"
EOF

COPY --chmod=0755 <<'EOF' /usr/local/bin/agentic-version-dockerd
#!/bin/sh
dockerd --version
EOF

USER claude

ENTRYPOINT ["/usr/local/bin/agentic-dockerd-entrypoint"]
