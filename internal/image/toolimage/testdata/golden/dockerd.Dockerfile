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

# Inner containers can't resolve the host alias, so their proxy needs its IP
resolve_proxy() {
  local json="$1"
  local host_ip
  if [[ "$json" != *"@$host_alias:"* ]]; then
    echo "$json"
    return
  fi

  host_ip="$(getent ahostsv4 "$host_alias" | awk 'NR == 1 { print $1 }' || true)"
  if [[ -z "$host_ip" ]]; then
    echo "warning: can't resolve $host_alias, so inner containers get no proxy" >&2
    jq 'del(.proxies)' <<< "$json"
    return
  fi

  echo "${json//@$host_alias:/@$host_ip:}"
}

# Give the docker CLI the run's proxy and registry logins
write_config() {
  local json
  json="$(base64 -d <<< "$config")"

  install -d -m 0700 "$config_dir"
  resolve_proxy "$json" > "$config_dir/config.json"
  export DOCKER_CONFIG="$config_dir"
}

# --- Main ---

unset AGENTIC_DOCKER_CONFIG AGENTIC_SKIP_ENTRYPOINT
if [[ -n "$config" ]]; then
  write_config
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
