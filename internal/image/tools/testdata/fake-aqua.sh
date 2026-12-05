#!/bin/sh
# Fake aqua: prints the GitHub token it sees, unset when not exported.
echo "token=${GITHUB_TOKEN-unset}"
