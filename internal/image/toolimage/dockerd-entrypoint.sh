#!/usr/bin/env bash
set -euo pipefail

# --- Variables ---

entrypoint={{.Entrypoint}}
host_alias={{.HostAlias}}
config_dir={{.ConfigDir}}
dockerd_timeout={{.DockerdTimeout}}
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

# Prints HTTPS_PROXY for inner containers, which can't resolve the host alias
find_proxy() {
  local proxy="${HTTPS_PROXY:-}"
  if [[ "$proxy" != *"@$host_alias:"* ]]; then
    echo "$proxy"
    return
  fi

  local host_ip
  host_ip="$(find_host_ip || true)"
  if [[ -z "$host_ip" ]]; then
    warn "can't resolve $host_alias, so inner containers get no proxy"
    return
  fi

  echo "${proxy/@$host_alias:/@$host_ip:}"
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

  if [[ -n "$config" ]]; then
    json="$(base64 -d <<< "$config")"
  fi

  if [[ -n "$proxy" ]]; then
    json="$(add_proxy "$json" "$proxy")"
  fi

  install -d -m 0700 "$config_dir"
  echo "$json" > "$config_dir/config.json"
}

# Waits until dockerd answers, as the VM starts it in the background
wait_for_dockerd() {
  local deadline=$((SECONDS + dockerd_timeout))
  until timeout 10 docker version > /dev/null 2>&1; do
    if ((SECONDS >= deadline)); then
      warn "dockerd didn't answer within $dockerd_timeout seconds"
      return
    fi
    sleep 0.2
  done
}

# --- Main ---

# Keeps them out of the tool
unset AGENTIC_DOCKER_CONFIG AGENTIC_SKIP_ENTRYPOINT

proxy="$(find_proxy)"
if [[ -n "$config" || -n "$proxy" ]]; then
  write_config "$proxy"
  export DOCKER_CONFIG="$config_dir"
fi

if [[ -n "$skip_entrypoint" ]]; then
  wait_for_dockerd
  exec "$@"
fi

exec "$entrypoint" "$@"
