#!/usr/bin/env bash
# Updates nvm's install.sh checksum from the commit its GitHub release attestation pins. Needs cosign.
#
# Usage: update-nvm-checksum.sh [path-to-versions.json] [path-to-checksums.json]
set -euo pipefail

# --- Variables ---

REPO="nvm-sh/nvm"
API="https://api.github.com/repos/${REPO}"

# GitHub's own Sigstore instance: no SCT, tlog or OIDC issuer; its TUF root comes over HTTPS.
CERT_IDENTITY="https://dotcom.releases.github.com"
PREDICATE_TYPE="https://in-toto.io/attestation/release/v0.2"
TUF_MIRROR="https://tuf-repo.github.com"

VERSIONS_FILE="${1:-internal/image/tools/versions.json}"
CHECKSUMS_FILE="${2:-internal/image/tools/checksums.json}"

# --- Functions ---

# Prints "nvm: <message>" to stderr and exits 1.
fail() {
  echo "nvm: $1" >&2
  exit 1
}

# Prints the sha of a git object from an API response file if its type is $2, else fails.
object_sha() {
  local file="$1" type="$2"
  jq -er --arg t "$type" '.object | select(.type == $t) | .sha' "$file" ||
    fail "expected a ${type} object in $(jq -c '.object' "$file")"
}

# --- Main ---

if ! command -v cosign &>/dev/null; then
  fail "cosign not found; install it to update the nvm checksum"
fi

VERSION=$(jq -r '.nvm' "$VERSIONS_FILE")
TAG="v${VERSION}"

TMP_DIR=$(mktemp -d)
# shellcheck disable=SC2064 # must expand now, not when the trap fires
trap "rm -rf '${TMP_DIR}'" EXIT

curl -fsSL "${API}/git/ref/tags/${TAG}" -o "${TMP_DIR}/ref.json" || fail "tag ${TAG} lookup failed"
tag_sha=$(object_sha "${TMP_DIR}/ref.json" tag)

BUNDLE="${TMP_DIR}/bundle.json"
curl -fsSL "${API}/attestations/sha1:${tag_sha}" -o "${TMP_DIR}/attestations.json" ||
  fail "no release attestation for ${TAG} (tag object ${tag_sha})"
jq -e '.attestations[0].bundle' "${TMP_DIR}/attestations.json" > "$BUNDLE" ||
  fail "no release attestation for ${TAG} (tag object ${tag_sha})"

INITIAL_ROOT="${TMP_DIR}/1.root.json"
curl -fsSL "${TUF_MIRROR}/1.root.json" -o "$INITIAL_ROOT" || fail "fetching GitHub's TUF root failed"

export TUF_ROOT="${TMP_DIR}/tuf"
if ! output=$(cosign initialize --mirror "$TUF_MIRROR" --root "$INITIAL_ROOT" 2>&1); then
  fail "fetching GitHub's trusted root from ${TUF_MIRROR} failed: ${output}"
fi

if ! output=$(cosign verify-blob-attestation \
  --bundle "$BUNDLE" \
  --new-bundle-format \
  --digest "$tag_sha" \
  --digestAlg sha1 \
  --type "$PREDICATE_TYPE" \
  --trusted-root "${TUF_ROOT}/tuf-repo.github.com/targets/trusted_root.json" \
  --use-signed-timestamps \
  --insecure-ignore-tlog \
  --insecure-ignore-sct \
  --certificate-identity "$CERT_IDENTITY" \
  --certificate-oidc-issuer-regexp '.*' 2>&1); then
  echo "nvm: release attestation check of ${TAG} failed; checksum not updated" >&2
  echo "  cosign: $output" >&2
  exit 1
fi

if ! jq -e --arg r "$REPO" --arg t "$TAG" \
  '.dsseEnvelope.payload | @base64d | fromjson | .predicate | .repository == $r and .tag == $t' \
  "$BUNDLE" >/dev/null; then
  fail "release attestation is not for ${REPO}@${TAG}; checksum not updated"
fi

curl -fsSL "${API}/git/tags/${tag_sha}" -o "${TMP_DIR}/tag.json" || fail "tag object ${tag_sha} lookup failed"
commit=$(object_sha "${TMP_DIR}/tag.json" commit)

SCRIPT="${TMP_DIR}/install.sh"
curl -fsSL "https://raw.githubusercontent.com/${REPO}/${commit}/install.sh" -o "$SCRIPT" ||
  fail "download of install.sh at ${commit} failed"
checksum=$(sha256sum "$SCRIPT" | cut -d' ' -f1)

tmp=$(mktemp)
jq --arg c "$checksum" '.nvm = $c' "$CHECKSUMS_FILE" > "$tmp"
mv "$tmp" "$CHECKSUMS_FILE"
echo "nvm: checksum of ${TAG} updated from install.sh at its attested commit ${commit}"
