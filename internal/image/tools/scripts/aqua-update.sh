#!/bin/sh
set -eu

# --- Variables ---

log_marker='{{.LogMarker}}'

# --- Main ---

# Bumps the packages of the aqua.yaml on stdin and prints it, then aqua's log
cat > aqua.yaml
if ! aqua update --only-package > update.log 2>&1; then
  cat update.log
  exit 1
fi
cat aqua.yaml
echo "$log_marker"
cat update.log
