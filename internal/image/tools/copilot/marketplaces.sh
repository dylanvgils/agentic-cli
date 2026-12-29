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
