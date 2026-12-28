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

# Adds the marketplace at $1 unless it already is, as adding isn't idempotent
tool_add_marketplace() {
  local dir="$1"

  if grep -qxF "$dir" <<< "$registered_paths"; then
    return
  fi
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

# Main
if [[ -n "${AGENTIC_MARKETPLACES:-}" ]]; then
  registered_paths="$(list_registered_paths || true)"
fi
