#!/bin/bash
# Fake copilot: prints TEST_LIST for "plugin marketplace list" and TEST_PLUGINS for "plugin list --json", and logs any other
# call's args to TEST_LOG. Installing the plugin TEST_FAIL_INSTALL fails.
if [[ "$*" == "plugin marketplace list" ]]; then
  printf '%s\n' "$TEST_LIST"
  exit
fi
if [[ "$*" == "plugin list --json" ]]; then
  printf '%s\n' "$TEST_PLUGINS"
  exit
fi
echo "$*" >> "$TEST_LOG"
if [[ -n "${TEST_FAIL_INSTALL:-}" && "$*" == "plugin install $TEST_FAIL_INSTALL" ]]; then
  exit 1
fi
