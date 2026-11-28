#!/usr/bin/env bash
# Updates the aqua tarball checksums in internal/image/tools/checksums.json from aqua's cosign-signed
# release checksums file, so a version bump only pins what aqua's release workflow signed. Needs cosign.
#
# Usage: update-aqua-checksums.sh [path-to-versions.json] [path-to-checksums.json]
set -euo pipefail

# --- Variables ---

# Signer of aqua's releases, a reusable workflow, so the repo and tag are pinned below too.
CERT_IDENTITY='^https://github\.com/suzuki-shunsuke/go-release-workflow/\.github/workflows/release\.yaml@.*$'
CERT_ISSUER="https://token.actions.githubusercontent.com"

VERSIONS_FILE="${1:-internal/image/tools/versions.json}"
CHECKSUMS_FILE="${2:-internal/image/tools/checksums.json}"

# --- Main ---

if ! command -v cosign &>/dev/null; then
  echo "aqua: cosign not found; install it to update the aqua checksums" >&2
  exit 1
fi

VERSION=$(jq -r '.aqua' "$VERSIONS_FILE")
RELEASE="https://github.com/aquaproj/aqua/releases/download/v${VERSION}"
NAME="aqua_${VERSION}_checksums.txt"

TMP_DIR=$(mktemp -d)
# shellcheck disable=SC2064 # must expand now, not when the trap fires
trap "rm -rf '${TMP_DIR}'" EXIT
SIGNED="${TMP_DIR}/${NAME}"

if ! curl -fsSL "${RELEASE}/${NAME}" -o "$SIGNED" ||
  ! curl -fsSL "${RELEASE}/${NAME}.sigstore.json" -o "${SIGNED}.sigstore.json"; then
  echo "aqua: download failed: ${NAME} or its signature bundle from ${RELEASE}" >&2
  exit 1
fi

if ! output=$(cosign verify-blob \
  --bundle "${SIGNED}.sigstore.json" \
  --certificate-identity-regexp "$CERT_IDENTITY" \
  --certificate-oidc-issuer "$CERT_ISSUER" \
  --certificate-github-workflow-repository aquaproj/aqua \
  --certificate-github-workflow-ref "refs/tags/v${VERSION}" \
  "$SIGNED" 2>&1); then
  echo "aqua: signature check of ${NAME} failed; checksums not updated" >&2
  echo "  cosign: $output" >&2
  exit 1
fi

amd64=$(awk '$2 == "aqua_linux_amd64.tar.gz" {print $1}' "$SIGNED")
arm64=$(awk '$2 == "aqua_linux_arm64.tar.gz" {print $1}' "$SIGNED")
if [[ -z "$amd64" || -z "$arm64" ]]; then
  echo "aqua: ${NAME} misses a linux tarball; checksums not updated" >&2
  exit 1
fi

tmp=$(mktemp)
jq --arg a "$amd64" --arg b "$arm64" '.aqua_amd64 = $a | .aqua_arm64 = $b' "$CHECKSUMS_FILE" > "$tmp"
mv "$tmp" "$CHECKSUMS_FILE"
echo "aqua: checksums of v${VERSION} updated from its signed checksums file"
