#!/usr/bin/env bash
# Verifies (or fixes) installer-script checksums in internal/image/tools/checksums.json.
#
# Two kinds of entries:
#  - pinned: checksum of a specific pinned tool version's install script, at a
#    version-scoped URL (nvm's install script, aqua's tarballs) - only changes when this
#    repo bumps that pinned version, so it's safe to check on every PR. --fix skips
#    these (the update-*-checksum(s).sh scripts pin them).
#  - live: checksum of a stable installer URL's *current* content, not tied to any
#    pinned tool version (claude/copilot/opencode) - can drift at any time
#    upstream, so --pinned-only skips these; only the daily scheduled refresh
#    workflow checks them, not per-PR CI.
#
# The live installers aren't signed, so --fix trusts their current download.
#
# Usage: verify-script-checksums.sh [--fix] [--pinned-only] [path-to-versions.json] [path-to-checksums.json]
set -euo pipefail

# --- Variables ---

FIX=false
PINNED_ONLY=false
status=0

# --- Functions ---

# Prints "<name>: <message>" to stderr.
err() {
  echo "$1: $2" >&2
}

# Checks one "<name> <url>" entry against checksums.json; --fix rewrites it in place.
check_one() {
  local name="$1" url="$2"
  local file="${TMP_DIR}/${name}"
  local expected actual

  if ! curl -fsSL "$url" -o "$file"; then
    err "$name" "download failed: $url"
    return 1
  fi

  expected=$(jq -r --arg n "$name" '.[$n]' "$CHECKSUMS_FILE")
  actual=$(sha256sum "$file" | cut -d' ' -f1)

  if [[ "$actual" = "$expected" ]]; then
    echo "$name: OK"
    return 0
  fi

  if [[ "$FIX" = false ]]; then
    err "$name" "content changed at $url; run make fix-checksums-all to update"
    echo "  pinned:  $expected" >&2
    echo "  current: $actual" >&2
    return 1
  fi

  local tmp
  tmp=$(mktemp)
  jq --arg n "$name" --arg c "$actual" '.[$n] = $c' "$CHECKSUMS_FILE" > "$tmp"
  mv "$tmp" "$CHECKSUMS_FILE"
  echo "$name: updated $expected -> $actual"
}

# Runs check_one over a newline-separated "<name> <url>" list, tracking failures in $status.
run_checks() {
  local entries="$1"
  while read -r name url; do
    [[ -n "$name" ]] || continue
    check_one "$name" "$url" || status=1
  done <<< "$entries"
}

# --- Main ---

while [[ $# -gt 0 ]]; do
  case "$1" in
    --fix) FIX=true; shift ;;
    --pinned-only) PINNED_ONLY=true; shift ;;
    *) break ;;
  esac
done

VERSIONS_FILE="${1:-internal/image/tools/versions.json}"
CHECKSUMS_FILE="${2:-internal/image/tools/checksums.json}"

NVM_VERSION=$(jq -r '.nvm' "$VERSIONS_FILE")
AQUA_VERSION=$(jq -r '.aqua' "$VERSIONS_FILE")
AQUA_RELEASE="https://github.com/aquaproj/aqua/releases/download/v${AQUA_VERSION}"

PINNED_ENTRIES="nvm https://raw.githubusercontent.com/nvm-sh/nvm/v${NVM_VERSION}/install.sh
aqua_amd64 ${AQUA_RELEASE}/aqua_linux_amd64.tar.gz
aqua_arm64 ${AQUA_RELEASE}/aqua_linux_arm64.tar.gz"
LIVE_ENTRIES="claude_install https://claude.ai/install.sh
copilot_install https://gh.io/copilot-install
opencode_install https://opencode.ai/v2/install"

TMP_DIR=$(mktemp -d)
# shellcheck disable=SC2064 # must expand now, not when the trap fires
trap "rm -rf '${TMP_DIR}'" EXIT

[[ "$FIX" = true ]] || run_checks "$PINNED_ENTRIES"
[[ "$PINNED_ONLY" = true ]] || run_checks "$LIVE_ENTRIES"

exit "$status"
