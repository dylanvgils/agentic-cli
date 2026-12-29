#!/usr/bin/env bash
set -euo pipefail

# --- Variables ---

entrypoint={{.Entrypoint}}
host_alias={{.HostAlias}}
config_dir={{.ConfigDir}}
config="${{"{"}}{{.ConfigEnv}}:-}"
skip_entrypoint="${{"{"}}{{.SkipEntrypoint}}:-}"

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

unset {{.ConfigEnv}} {{.SkipEntrypoint}}
if [[ -n "$config" ]]; then
  write_config
fi

if [[ -n "$skip_entrypoint" ]]; then
  exec "$@"
fi

exec "$entrypoint" "$@"
