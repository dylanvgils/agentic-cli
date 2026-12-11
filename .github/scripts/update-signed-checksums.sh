#!/usr/bin/env bash
# Pins the nvm and aqua checksums in checksums.json from signed upstream data. Needs gh and cosign.
#
# Usage: update-signed-checksums.sh [path-to-versions.json] [path-to-checksums.json]
set -euo pipefail

# --- Variables ---

VERSIONS_FILE="${1:-internal/image/versions/versions.json}"
CHECKSUMS_FILE="${2:-internal/image/versions/checksums.json}"

# --- Functions ---

# Runs a command silently; shows its output only if it fails.
quiet() {
  local out
  if ! out=$("$@" 2>&1); then
    echo "$out" >&2
    return 1
  fi
}

# Sets checksums.json key $1 to sha256 $2; prints OK or the old and new sha.
pin() {
  local key="$1" sha="$2" current
  if [[ ! "$sha" =~ ^[0-9a-f]{64}$ ]]; then
    echo "${key}: not a sha256: '${sha}'; checksums not updated" >&2
    exit 1
  fi
  current=$(jq -r --arg k "$key" '.[$k]' "$CHECKSUMS_FILE")
  if [[ "$sha" = "$current" ]]; then
    echo "${key}: OK"
    return 0
  fi
  jq --arg k "$key" --arg v "$sha" '.[$k] = $v' "$CHECKSUMS_FILE" > "${TMP_DIR}/checksums.json"
  cp "${TMP_DIR}/checksums.json" "$CHECKSUMS_FILE"
  echo "${key}: updated ${current} -> ${sha}"
}

# nvm: install.sh at the commit of the tag that GitHub's release attestation signs.
update_nvm() {
  local tag tag_sha commit
  tag="v$(jq -r '.nvm' "$VERSIONS_FILE")"
  echo "== nvm ${tag}"

  quiet gh release verify "$tag" --repo nvm-sh/nvm

  tag_sha=$(gh api "repos/nvm-sh/nvm/git/ref/tags/${tag}" --jq '.object.sha')
  commit=$(gh api "repos/nvm-sh/nvm/git/tags/${tag_sha}" --jq '.object.sha')
  curl --proto '=https' --tlsv1.2 -fsSL "https://raw.githubusercontent.com/nvm-sh/nvm/${commit}/install.sh" -o "${TMP_DIR}/install.sh"
  pin nvm "$(sha256sum "${TMP_DIR}/install.sh" | cut -d' ' -f1)"
}

# aqua: tarball hashes from its release checksums file, signed by aqua's release workflow.
update_aqua() {
  local version
  version=$(jq -r '.aqua' "$VERSIONS_FILE")
  echo "== aqua v${version}"
  local release="https://github.com/aquaproj/aqua/releases/download/v${version}"
  local name="aqua_${version}_checksums.txt"
  local file="${TMP_DIR}/${name}"

  curl --proto '=https' --tlsv1.2 -fsSL "${release}/${name}" -o "$file"
  curl --proto '=https' --tlsv1.2 -fsSL "${release}/${name}.sigstore.json" -o "${file}.sigstore.json"
  # Signer is a reusable workflow, so the repo and tag are pinned too.
  quiet cosign verify-blob \
    --bundle "${file}.sigstore.json" \
    --certificate-identity-regexp '^https://github\.com/suzuki-shunsuke/go-release-workflow/\.github/workflows/release\.yaml@' \
    --certificate-oidc-issuer https://token.actions.githubusercontent.com \
    --certificate-github-workflow-repository aquaproj/aqua \
    --certificate-github-workflow-ref "refs/tags/v${version}" \
    "$file"

  pin aqua_amd64 "$(awk '$2 == "aqua_linux_amd64.tar.gz" {print $1}' "$file")"
  pin aqua_arm64 "$(awk '$2 == "aqua_linux_arm64.tar.gz" {print $1}' "$file")"
}

# --- Main ---

for tool in gh cosign; do
  command -v "$tool" >/dev/null || { echo "${tool} not found; install it to update the checksums" >&2; exit 1; }
done

TMP_DIR=$(mktemp -d)
# shellcheck disable=SC2064 # must expand now, not when the trap fires
trap "rm -rf '${TMP_DIR}'" EXIT

update_nvm
echo
update_aqua
