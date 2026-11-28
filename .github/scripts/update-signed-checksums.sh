#!/usr/bin/env bash
# Pins the nvm and aqua checksums in checksums.json from signed upstream data. Needs cosign.
#
# Usage: update-signed-checksums.sh [path-to-versions.json] [path-to-checksums.json]
set -euo pipefail

# --- Variables ---

VERSIONS_FILE="${1:-internal/image/tools/versions.json}"
CHECKSUMS_FILE="${2:-internal/image/tools/checksums.json}"

# --- Functions ---

# Sets checksums.json key $1 to sha256 $2.
pin() {
  if [[ ! "$2" =~ ^[0-9a-f]{64}$ ]]; then
    echo "$1: not a sha256: '$2'; checksums not updated" >&2
    exit 1
  fi
  jq --arg k "$1" --arg v "$2" '.[$k] = $v' "$CHECKSUMS_FILE" > "${TMP_DIR}/checksums.json"
  cp "${TMP_DIR}/checksums.json" "$CHECKSUMS_FILE"
  echo "$1: $2"
}

# Runs a command, printing its output only when it fails (cosign warns on every expected run).
quiet() {
  local output
  if ! output=$("$@" 2>&1); then
    echo "$output" >&2
    return 1
  fi
}

# nvm: install.sh at the commit of the tag that GitHub's release attestation signs.
update_nvm() {
  local tag tag_sha commit
  tag="v$(jq -r '.nvm' "$VERSIONS_FILE")"
  local api="https://api.github.com/repos/nvm-sh/nvm"
  local bundle="${TMP_DIR}/nvm.sigstore.json"

  tag_sha=$(curl -fsSL "${api}/git/ref/tags/${tag}" | jq -r '.object.sha')
  curl -fsSL "${api}/attestations/sha1:${tag_sha}" | jq '.attestations[0].bundle' > "$bundle"

  # GitHub's own Sigstore instance: no SCT, tlog or OIDC issuer; its TUF root comes over HTTPS.
  curl -fsSL https://tuf-repo.github.com/1.root.json -o "${TMP_DIR}/root.json"
  TUF_ROOT="${TMP_DIR}/tuf" quiet cosign initialize --mirror https://tuf-repo.github.com --root "${TMP_DIR}/root.json"
  quiet cosign verify-blob-attestation \
    --bundle "$bundle" \
    --digest "$tag_sha" \
    --digestAlg sha1 \
    --type https://in-toto.io/attestation/release/v0.2 \
    --trusted-root "${TMP_DIR}/tuf/tuf-repo.github.com/targets/trusted_root.json" \
    --use-signed-timestamps \
    --insecure-ignore-tlog \
    --insecure-ignore-sct \
    --certificate-identity https://dotcom.releases.github.com \
    --certificate-oidc-issuer-regexp '.*'
  if ! jq -e --arg t "$tag" '.dsseEnvelope.payload | @base64d | fromjson | .predicate
    | .repository == "nvm-sh/nvm" and .tag == $t' "$bundle" >/dev/null; then
    echo "nvm: attestation is not for nvm-sh/nvm@${tag}; checksums not updated" >&2
    exit 1
  fi
  echo "nvm: release attestation of ${tag} verified"

  commit=$(curl -fsSL "${api}/git/tags/${tag_sha}" | jq -r '.object.sha')
  curl -fsSL "https://raw.githubusercontent.com/nvm-sh/nvm/${commit}/install.sh" -o "${TMP_DIR}/install.sh"
  pin nvm "$(sha256sum "${TMP_DIR}/install.sh" | cut -d' ' -f1)"
}

# aqua: tarball hashes from its release checksums file, signed by aqua's release workflow.
update_aqua() {
  local version
  version=$(jq -r '.aqua' "$VERSIONS_FILE")
  local release="https://github.com/aquaproj/aqua/releases/download/v${version}"
  local name="aqua_${version}_checksums.txt"
  local file="${TMP_DIR}/${name}"

  curl -fsSL "${release}/${name}" -o "$file"
  curl -fsSL "${release}/${name}.sigstore.json" -o "${file}.sigstore.json"
  # Signer is a reusable workflow, so the repo and tag are pinned too.
  quiet cosign verify-blob \
    --bundle "${file}.sigstore.json" \
    --certificate-identity-regexp '^https://github\.com/suzuki-shunsuke/go-release-workflow/\.github/workflows/release\.yaml@' \
    --certificate-oidc-issuer https://token.actions.githubusercontent.com \
    --certificate-github-workflow-repository aquaproj/aqua \
    --certificate-github-workflow-ref "refs/tags/v${version}" \
    "$file"
  echo "aqua: signature of ${name} verified"

  pin aqua_amd64 "$(awk '$2 == "aqua_linux_amd64.tar.gz" {print $1}' "$file")"
  pin aqua_arm64 "$(awk '$2 == "aqua_linux_arm64.tar.gz" {print $1}' "$file")"
}

# --- Main ---

command -v cosign >/dev/null || { echo "cosign not found; install it to update the checksums" >&2; exit 1; }

TMP_DIR=$(mktemp -d)
# shellcheck disable=SC2064 # must expand now, not when the trap fires
trap "rm -rf '${TMP_DIR}'" EXIT

update_nvm
update_aqua
