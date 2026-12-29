#!/usr/bin/env bash
set -euo pipefail

# --- Variables ---

entrypoint={{.Entrypoint}}
host_alias={{.HostAlias}}
config_dir={{.ConfigDir}}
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
