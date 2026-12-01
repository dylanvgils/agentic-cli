#!/bin/sh
set -eu

# --- Main ---

# Runs aqua with the script's args on the aqua.yaml on stdin; aqua's log only on failure
cat > aqua.yaml
if ! aqua "$@" > out.txt 2> aqua.log; then
  cat aqua.log
  exit 1
fi
cat out.txt
