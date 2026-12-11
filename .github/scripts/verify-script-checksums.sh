#!/usr/bin/env bash
# Verifies (or fixes) download checksums in internal/image/versions/checksums.json.
# --pinned-only skips the live entries; --fix only fixes them.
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

  jq --arg n "$name" --arg c "$actual" '.[$n] = $c' "$CHECKSUMS_FILE" > "${TMP_DIR}/checksums.json"
  cp "${TMP_DIR}/checksums.json" "$CHECKSUMS_FILE"
  echo "$name: updated $expected -> $actual"
}

# Prints section header $1, then runs check_one over the "<name> <url>" entries after it, tracking failures in $status.
run_checks() {
  local name url entry
  echo "== $1"
  shift
  for entry in "$@"; do
    read -r name url <<< "$entry"
    check_one "$name" "$url" || status=1
  done
}

# --- Main ---

while [[ $# -gt 0 ]]; do
  case "$1" in
    --fix) FIX=true; shift ;;
    --pinned-only) PINNED_ONLY=true; shift ;;
    *) break ;;
  esac
done

VERSIONS_FILE="${1:-internal/image/versions/versions.json}"
CHECKSUMS_FILE="${2:-internal/image/versions/checksums.json}"

NVM_VERSION=$(jq -r '.nvm' "$VERSIONS_FILE")
AQUA_VERSION=$(jq -r '.aqua' "$VERSIONS_FILE")
AQUA_RELEASE="https://github.com/aquaproj/aqua/releases/download/v${AQUA_VERSION}"

# Pinned "<checksums.json key> <url>" lines: version-scoped URLs that only change with versions.json.
# update-signed-checksums.sh pins them, so --fix skips them.
PINNED_ENTRIES=(
  "nvm https://raw.githubusercontent.com/nvm-sh/nvm/v${NVM_VERSION}/install.sh"
  "aqua_amd64 ${AQUA_RELEASE}/aqua_linux_amd64.tar.gz"
  "aqua_arm64 ${AQUA_RELEASE}/aqua_linux_arm64.tar.gz"
)

# Live "<checksums.json key> <url>" lines: unversioned installer URLs that can change upstream any time.
# They aren't signed, so --fix trusts the current download.
LIVE_ENTRIES=(
  "claude_install https://claude.ai/install.sh"
  "copilot_install https://gh.io/copilot-install"
  "opencode_install https://opencode.ai/v2/install"
  "pi_install https://pi.dev/install.sh"
)

TMP_DIR=$(mktemp -d)
# shellcheck disable=SC2064 # must expand now, not when the trap fires
trap "rm -rf '${TMP_DIR}'" EXIT

[[ "$FIX" = true ]] || run_checks pinned "${PINNED_ENTRIES[@]}"
[[ "$FIX" = true || "$PINNED_ONLY" = true ]] || echo
[[ "$PINNED_ONLY" = true ]] || run_checks live "${LIVE_ENTRIES[@]}"

exit "$status"
