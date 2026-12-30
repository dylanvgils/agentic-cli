#!/usr/bin/env bash
# Regression harness of agentic, for the regression-check skill.

# --- Variables ---
# shellcheck disable=SC2034 # read by compare.sh
SHIMS=(docker git)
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

# aqua_update stands in for the aqua helper container: every v1.0.0 becomes v1.1.0.
aqua_update() {
  sed --expression 1d --expression 's/@v1\.0\.0/@v1.1.0/'
  echo "--- agentic: aqua log ---"
}

# shim_docker builds stub images, fakes aqua and tool runs, and hides build progress and random list order.
shim_docker() {
  local subcommand=$1 call="$*" context="${*: -1}"
  if [[ "$subcommand" == build ]]; then
    # Only tool image builds pass the host user; the aqua image downloads from GitHub
    if [[ "$call" == *HOST_UID* || "$call" == *agentic-aqua* ]]; then
      echo "FROM busybox" >"$context/Dockerfile"
    fi
    real docker build --quiet "${@:2}"
  elif [[ "$subcommand" == run && "$call" == *" agentic-aqua "* ]]; then
    aqua_update
  elif [[ "$subcommand" == run && "$call" == *" agentic-version-"* && -n "${TOOL_VERSION:-}" ]]; then
    # A case sets TOOL_VERSION, as the stub image has no tool
    echo "$TOOL_VERSION"
  elif [[ "$subcommand" == run && "$call" == *" --tty "* ]]; then
    # The stub image has no tool, only a shell that waits for input
    echo "tool ran"
  elif [[ "$subcommand" == images && "$call" == *Repository* ]]; then
    real docker "$@" | sort
  else
    real docker "$@"
  fi
}

# shim_git fakes a clone; a fetch and reset do nothing.
shim_git() {
  if [[ "$*" == *clone* ]]; then
    mkdir -p "${*: -1}"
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

# age prints how many whole days ago timestamp $1 was.
age() {
  local timestamp=$1 seconds
  if [[ -z "$timestamp" ]]; then
    echo none
    return
  fi

  seconds=$(($(date +%s) - $(date --date="$timestamp" +%s)))
  echo "$((seconds / 86400))d"
}

# list_labels prints each image's agentic labels, with ages instead of timestamps.
list_labels() {
  local image key value
  for image in $(list_images); do
    docker inspect --format '{{range $key, $value := .Config.Labels}}{{$key}} {{$value}}{{"\n"}}{{end}}' "$image" |
      while read -r key value; do
        case "$key" in
          agentic.built | agentic.pulled | agentic.apt.refreshed)
            echo "$image $key: $(age "$value") old"
            ;;
          agentic.*)
            echo "$image $key: $value"
            ;;
          *)
            # Not an agentic label
            ;;
        esac
      done
  done
}

state() {
  list_images
  list_labels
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
    --expression 's#docker:pid:[0-9]+#docker:pid:N#g' \
    --expression 's#[0-9]{8}-[0-9]{6}-#TIME-#g' \
    --expression 's#"duration_ms":[0-9]+#"duration_ms":N#g' \
    --expression 's#/tmp/tmp\.[A-Za-z0-9]+#WORK#g' \
    --expression 's#[0-9a-f]{12,64}#HEX#g' \
    --expression 's#(CACHEBUST|cachebust|agentic\.version)=[^ ]*#\1=X#g' \
    --expression 's#(agentic\.cachebust: )TIME#\1new#g' \
    --expression 's#reclaimed .*#reclaimed X#'
}

# remove_images deletes the images in parallel.
remove_images() {
  list_images |
    xargs --no-run-if-empty --max-args=1 --max-procs=10 docker rmi --force
}

cleanup() {
  remove_images >/dev/null 2>&1
  list_volumes | xargs --no-run-if-empty docker volume rm --force >/dev/null 2>&1
  docker network rm agentic-net >/dev/null 2>&1
  docker image prune --force --filter "label=$project_label" >/dev/null
}
