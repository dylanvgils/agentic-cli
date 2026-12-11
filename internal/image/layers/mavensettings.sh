# Render the Maven proxy settings for the maven integration

# Variables
maven_port="${ {{- .PortEnv}}:-}"
maven_port_placeholder={{.PortPlaceholder}}
maven_template={{.SettingsTemplate}}
maven_settings={{.Settings}}

# Main
if [[ -n "$maven_port" && -f "$maven_template" ]]; then
  sed "s/$maven_port_placeholder/$maven_port/" "$maven_template" > "$maven_settings"
  export MAVEN_ARGS="--global-settings $maven_settings${MAVEN_ARGS:+ $MAVEN_ARGS}"
fi
