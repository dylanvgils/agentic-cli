#!/bin/sh
set -eu

# --- Main ---

# The first stdin line is the GitHub token, empty without one; the rest is aqua.yaml
token=''
IFS= read -r token || true
if [ -n "$token" ]; then
  GITHUB_TOKEN=$token
  export GITHUB_TOKEN
fi

# Runs aqua with the script's args on that aqua.yaml; aqua's log only on failure
cat > aqua.yaml
if ! aqua "$@" > out.txt 2> aqua.log; then
  cat aqua.log
  exit 1
fi
cat out.txt
