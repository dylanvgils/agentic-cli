# Sync AGENTIC_MARKETPLACES and AGENTIC_MARKETPLACE_PLUGINS with the tool, using its commands above

# Variables
marketplaces_dir="$HOME/{{.Dir}}"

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
