# Claude's marketplace commands

# Variables
# Adding replaces a marketplace with the same name and keeps its plugins
deregister_first=false

# Functions
# Prints "NAME<tab>PATH" per local marketplace
list_local_marketplaces() {
  claude plugin marketplace list --json 2>/dev/null |
    jq -r '.[] | select(.source == "directory") | [.name, .installLocation] | @tsv' 2>/dev/null
}

# Prints <plugin>@<marketplace> per enabled plugin
list_enabled_plugins() {
  claude plugin list --json 2>/dev/null |
    jq -r '.[] | select(.enabled) | .id' 2>/dev/null
}

tool_add_marketplace() {
  local dir="$1"
  claude plugin marketplace add "$dir" --scope user
}

tool_remove_marketplace() {
  local name="$1"
  claude plugin marketplace remove "$name" --scope user
}

tool_install_plugin() {
  local id="$1"
  claude plugin install "$id" --scope user
}
