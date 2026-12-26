#!/bin/bash
# Fake copilot: prints TEST_LIST for "plugin marketplace list --json" and TEST_PLUGINS for "plugin list --json", and logs any other
# call's args to TEST_LOG.
if [[ "$*" == "plugin marketplace list --json" ]]; then
  printf '%s\n' "$TEST_LIST"
  exit
fi
if [[ "$*" == "plugin list --json" ]]; then
  printf '%s\n' "$TEST_PLUGINS"
  exit
fi
echo "$*" >> "$TEST_LOG"
