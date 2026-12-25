# Sync AGENTIC_MARKETPLACES with Copilot's registered marketplaces

# Variables
marketplaces_dir="$HOME/{{.Dir}}"

# Functions
warn() {
  echo "warning: $1" >&2
}

# Prints "NAME<tab>PATH" per local marketplace, parsed from "NAME (Local: PATH)" lines
list_local_marketplaces() {
  copilot plugin marketplace list 2>/dev/null |
    awk '
      i = index($0, " (Local: ") {
        name = substr($0, 1, i - 1)
        sub(/^.*[ \t]/, "", name)
        path = substr($0, i + 9)
        sub(/\)$/, "", path)
        print name "\t" path
      }'
}

# Prints the path of each local marketplace
list_registered_paths() {
  list_local_marketplaces |
    cut -f2
}

# Prints <plugin>@<marketplace> per enabled plugin
list_enabled_plugins() {
  copilot plugin list --json 2>/dev/null |
    jq -r '.[] | select(.enabled) | "\(.name)@\(.marketplace)"' 2>/dev/null
}

# Registers marketplace $1 unless its path already is, as adding isn't idempotent
register_marketplace() {
  local name="$1"
  local dir="$marketplaces_dir/$name"

  if [[ ! -d "$dir" ]]; then
    return
  fi
  if grep -qxF "$dir" <<< "$registered_paths"; then
    return
  fi
  copilot plugin marketplace add "$dir" || warn "failed to register marketplace $name"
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
  copilot plugin marketplace remove --force "$name" || warn "failed to deregister marketplace $name"
}

# Prints the manifest name of the marketplace at path $1
registered_name() {
  awk -F'\t' -v path="$1" '$2 == path { print $1; exit }' <<< "$local_marketplaces"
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
  copilot plugin install "$id" < /dev/null >&2 || warn "failed to install plugin $entry"
}

# Main
if [[ -n "${AGENTIC_MARKETPLACES:-}" ]]; then
  registered_paths="$(list_registered_paths)"
  IFS=',' read -ra marketplace_names <<< "$AGENTIC_MARKETPLACES"
  for name in "${marketplace_names[@]}"; do
    register_marketplace "$name"
  done
fi

while IFS=$'\t' read -r name path; do
  deregister_if_unmounted "$name" "$path"
done < <(list_local_marketplaces)

if [[ -n "${AGENTIC_MARKETPLACE_PLUGINS:-}" ]]; then
  local_marketplaces="$(list_local_marketplaces || true)"
  enabled_plugins="$(list_enabled_plugins || true)"
  IFS=',' read -ra plugin_entries <<< "$AGENTIC_MARKETPLACE_PLUGINS"
  for entry in "${plugin_entries[@]}"; do
    install_plugin "$entry"
  done
fi
