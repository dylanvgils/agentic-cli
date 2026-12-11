#!/bin/sh
set -eu

# --- Variables ---

log_marker='{{.LogMarker}}'

# --- Main ---

# The first stdin line is the GitHub token, empty without one; the rest is aqua.yaml
token=''
IFS= read -r token || true
if [ -n "$token" ]; then
  GITHUB_TOKEN=$token
  export GITHUB_TOKEN
fi

# Bumps the packages of that aqua.yaml and prints it, then aqua's log
cat > aqua.yaml
if ! aqua update --only-package > update.log 2>&1; then
  cat update.log
  exit 1
fi
cat aqua.yaml
echo "$log_marker"
cat update.log
