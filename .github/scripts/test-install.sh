#!/usr/bin/env bash
# Runs one step of the macOS job in install.yml: test-install.sh <step>
set -euo pipefail

# --- Variables ---

INSTALL_PATH="${HOME}/.local/bin/agentic"
DATA_DIR="${HOME}/.agentic"
OLD_BINARY="${RUNNER_TEMP}/agentic-old"
# Older than any release, so an install or upgrade always changes the version
OLD_VERSION="v0.1.0"
VERSION_VAR="github.com/dylanvgils/agentic-cli/internal/infra/buildinfo.Version"

# --- Functions ---

fail() {
  echo "Error: $1" >&2
  exit 1
}

# run_install_script feeds install.sh to bash on stdin, as the docs do.
run_install_script() {
  bash -s -- "$@" <install.sh
}

# place_old_binary removes first: macOS kills a signed binary that was written over.
place_old_binary() {
  rm -f "${INSTALL_PATH}"
  cp "${OLD_BINARY}" "${INSTALL_PATH}"
}

check_version_changed() {
  local version
  version=$("${INSTALL_PATH}" version)
  echo "${version}"

  if [[ "${version}" == *"${OLD_VERSION}"* ]]; then
    fail "the old version is still installed"
  fi
}

build_old() {
  go build -ldflags "-X ${VERSION_VAR}=${OLD_VERSION}" -o "${OLD_BINARY}" ./cmd/cli
}

# use_github_token avoids the rate limit for anonymous API calls on shared runner IPs.
use_github_token() {
  echo "header = \"Authorization: Bearer ${GITHUB_TOKEN}\"" >"${HOME}/.curlrc"
}

install_latest() {
  run_install_script
  check_version_changed
}

install_while_running() {
  place_old_binary

  # Waits for a secret on the open stdin
  local stdin="${RUNNER_TEMP}/stdin"
  mkfifo "${stdin}"
  exec 3<>"${stdin}"
  "${INSTALL_PATH}" secret set install-test <&3 &
  local pid=$!
  sleep 5

  run_install_script

  if ! kill "${pid}"; then
    fail "the running agentic stopped before the install was done"
  fi
  check_version_changed
}

upgrade() {
  place_old_binary
  "${INSTALL_PATH}" upgrade
  check_version_changed
}

remove() {
  mkdir -p "${DATA_DIR}"

  local out
  out=$(run_install_script --remove)
  echo "${out}"

  if [[ "${out}" != *"Kept ${DATA_DIR}"* ]]; then
    fail "the data directory isn't reported as kept"
  fi
  if [[ ! -d "${DATA_DIR}" ]]; then
    fail "the data directory is gone"
  fi
  if [[ -e "${INSTALL_PATH}" ]]; then
    fail "the binary is still there"
  fi
}

# --- Main ---

case "${1:-}" in
build-old) build_old ;;
use-github-token) use_github_token ;;
install) install_latest ;;
install-while-running) install_while_running ;;
upgrade) upgrade ;;
remove) remove ;;
*) fail "unknown step: ${1:-}" ;;
esac
