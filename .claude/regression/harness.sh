#!/usr/bin/env bash
# Regression harness of agentic, for the regression-check skill.

# --- Variables ---
# shellcheck disable=SC2034 # read by compare.sh
SHIMS=(docker)
project_label="project=agentic-cli"

# --- Functions ---
guard() {
  # seed deletes agentic's images and volumes
  if [[ "${DOCKER_HOST:-}" != *agentic-docker* ]]; then
    echo "DOCKER_HOST isn't the sandbox's Docker sidecar" >&2
    return 1
  fi
}

build() {
  local src=$1 bin=$2
  (cd "$src" && CGO_ENABLED=0 go build -o "$bin/agentic" ./cmd/cli)
}

invoke() {
  local bin=$1
  shift
  echo y | AGENTIC_HOME="$STATE_DIR" "$bin/agentic" "$@"
}

# shim_docker builds stub tool images and hides build progress and random list order.
shim_docker() {
  local call="$*" context="${*: -1}"
  if [[ "$1" == build ]]; then
    # Only tool image builds pass the host user
    if [[ "$call" == *HOST_UID* ]]; then
      echo "FROM busybox" >"$context/Dockerfile"
    fi
    real docker build --quiet "${@:2}"
  elif [[ "$1" == images && "$call" == *Repository* ]]; then
    real docker "$@" | sort
  else
    real docker "$@"
  fi
}

list_images() {
  docker images --format '{{.Repository}}' --filter "label=$project_label" |
    grep --invert-match '<none>' |
    sort --unique
}

list_volumes() {
  docker volume ls --quiet --filter "label=$project_label"
}

stub_image() {
  local image=$1
  shift
  echo "FROM busybox" | docker build --quiet --label "$project_label" "$@" --tag "$image" - >/dev/null
}

seed() {
  local namespace tool volume
  cleanup

  for namespace in agentic work; do
    for tool in claude copilot pi; do
      stub_image "$namespace-$tool" \
        --label "agentic.namespace=$namespace" \
        --label "agentic.tool=$tool" \
        --label agentic.tool.version=1.0.0 &
    done
  done
  for tool in proxy dind aqua; do
    stub_image "agentic-$tool" --label "agentic.tool=$tool" &
  done
  stub_image agentic-base &
  wait

  docker network create --label "$project_label" agentic-net >/dev/null
  for volume in aa bb cc; do
    docker volume create --label "$project_label" "$volume" >/dev/null
  done
  mkdir -p "$STATE_DIR/tools/claude" "$STATE_DIR/tools/pi"
}

state() {
  list_images
  list_volumes
  docker network ls --format '{{.Name}}' --filter "label=$project_label"
  list_data
}

# list_data prints the data dir's folders and files, then each line of its text files.
list_data() {
  (
    cd "$STATE_DIR" || exit 1
    find . | sort
    grep --recursive --binary-files=without-match '' . | sort
  )
}

normalize() {
  sed --regexp-extended \
    --expression 's#agentic-build-[0-9]+#TMP#g' \
    --expression 's#[0-9a-f]{12,64}#HEX#g' \
    --expression 's#(CACHEBUST|cachebust|agentic\.version)=[^ ]*#\1=X#g' \
    --expression 's#reclaimed .*#reclaimed X#'
}

cleanup() {
  list_images | xargs --no-run-if-empty docker rmi --force >/dev/null 2>&1
  list_volumes | xargs --no-run-if-empty docker volume rm --force >/dev/null 2>&1
  docker network rm agentic-net >/dev/null 2>&1
  docker image prune --force --filter "label=$project_label" >/dev/null
}
