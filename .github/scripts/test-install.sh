#!/usr/bin/env bash
# Runs one step of the Linux and macOS jobs in reusable-install.yml: test-install.sh <step>
set -euo pipefail

# --- Variables ---

INSTALL_PATH="${HOME}/.local/bin/agentic"
DATA_DIR="${HOME}/.agentic"
OLD_BINARY="${RUNNER_TEMP}/agentic-old"
# Older than the latest release, so an install or upgrade changes the version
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

# start_old_binary leaves it waiting for a secret on an open stdin and sets OLD_PID.
start_old_binary() {
  local stdin="${RUNNER_TEMP}/stdin"
  mkfifo "${stdin}"
  exec 3<>"${stdin}"

  "${INSTALL_PATH}" secret set install-test <&3 &
  OLD_PID=$!
  sleep 5
}

stop_old_binary() {
  if ! kill "${OLD_PID}"; then
    fail "the running agentic stopped before the install was done"
  fi
}

build_old() {
  go build -ldflags "-X ${VERSION_VAR}=${OLD_VERSION}" -o "${OLD_BINARY}" ./cmd/cli
}

# use_github_token sends it only to the API, which rate limits anonymous calls per IP.
use_github_token() {
  echo "machine api.github.com login x-access-token password ${GITHUB_TOKEN}" >"${HOME}/.netrc"
  echo "netrc" >"${HOME}/.curlrc"
}

install_latest() {
  run_install_script
  check_version_changed
}

install_while_running() {
  place_old_binary
  start_old_binary
  run_install_script
  stop_old_binary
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
