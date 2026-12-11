#!/bin/bash
# Fake claude: prints TEST_LIST for "plugin marketplace list --json" and logs any other call's args to TEST_LOG.
if [[ "$*" == "plugin marketplace list --json" ]]; then
  printf '%s\n' "$TEST_LIST"
  exit
fi
echo "$*" >> "$TEST_LOG"
