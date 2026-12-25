# Sync AGENTIC_MARKETPLACES with Claude's registered marketplaces

# Variables
marketplaces_dir="$HOME/{{.Dir}}"

# Main
# Register AGENTIC_MARKETPLACES into the Claude container
if [[ -n "${AGENTIC_MARKETPLACES:-}" ]]; then
  IFS=',' read -ra marketplace_names <<< "$AGENTIC_MARKETPLACES"
  for name in "${marketplace_names[@]}"; do
    dir="$marketplaces_dir/$name"
    [[ -d "$dir" ]] || continue
    claude plugin marketplace add "$dir" --scope user || echo "warning: failed to register marketplace $name" >&2
  done
fi

# Deregister marketplaces this container no longer mounts, e.g. removed from .agenticrc.toml
while IFS=$'\t' read -r name loc; do
  [[ -n "$name" && "$(dirname -- "$loc")" == "$marketplaces_dir" && ! -d "$loc" ]] || continue
  claude plugin marketplace remove "$name" --scope user || echo "warning: failed to deregister marketplace $name" >&2
done < <(claude plugin marketplace list --json 2>/dev/null | jq -r '.[] | select(.source=="directory") | [.name, .installLocation] | @tsv' 2>/dev/null)

# Install the plugins listed in AGENTIC_MARKETPLACE_PLUGINS, each as <marketplace>/<plugin>
if [[ -n "${AGENTIC_MARKETPLACE_PLUGINS:-}" ]]; then
  registered="$(claude plugin marketplace list --json 2>/dev/null | jq -r '.[] | select(.source=="directory") | [.installLocation, .name] | @tsv' 2>/dev/null || true)"
  enabled="$(claude plugin list --json 2>/dev/null | jq -r '.[] | select(.enabled) | .id' 2>/dev/null || true)"
  IFS=',' read -ra plugin_entries <<< "$AGENTIC_MARKETPLACE_PLUGINS"
  for entry in "${plugin_entries[@]}"; do
    dir="$marketplaces_dir/${entry%%/*}"
    marketplace="$(awk -F'\t' -v dir="$dir" '$1 == dir { print $2; exit }' <<< "$registered")"
    if [[ -z "$marketplace" ]]; then
      echo "warning: failed to install plugin $entry: marketplace not registered" >&2
      continue
    fi
    id="${entry#*/}@$marketplace"
    grep -qxF -- "$id" <<< "$enabled" && continue
    claude plugin install "$id" --scope user < /dev/null >&2 || echo "warning: failed to install plugin $entry" >&2
  done
fi
