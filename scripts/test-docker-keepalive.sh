#!/usr/bin/env bash
# Checks that the image's default non-root user can hold reconnect locks (#95).
# Runs without a network and without credentials: ipgw-web only listens on the
# container's loopback address, where no admin token is configured or required.
set -euo pipefail

image="${1:?usage: test-docker-keepalive.sh IMAGE}"
base=http://127.0.0.1:19234/api/v1
second=http://127.0.0.1:19235/api/v1

# IDs assigned by Docker, set only after this run created the resource, so
# cleanup never touches anything else.
container=""
volume=""

remove_container() {
  if [ -n "$container" ]; then
    docker rm --force "$container" >/dev/null
    container=""
  fi
}

cleanup() {
  remove_container || true
  if [ -n "$volume" ]; then docker volume rm "$volume" >/dev/null || true; fi
}
trap cleanup EXIT

# Report the container state only. Logs may hold more than a test should print.
fail() {
  echo "$1" >&2
  if [ -n "$container" ]; then
    docker inspect --format 'container: {{.State.Status}}, exit code {{.State.ExitCode}}' "$container" >&2 || true
  fi
  exit 1
}

api() {
  docker exec "$container" wget -T 3 -qO- "$@"
}

wait_ready() {
  for ((attempt = 0; attempt < 60; attempt++)); do
    if docker exec "$container" wget -T 1 -qO- "$1/health" >/dev/null 2>&1; then return; fi
    sleep 0.5
  done
  fail "ipgw-web did not become ready"
}

start() {
  container="$(docker create --network none --volume "$volume:/data" \
    "$image" --keepalive --listen 127.0.0.1:19234)"
  docker start "$container" >/dev/null || fail "the container did not start"
  wait_ready "$base"
}

add_rule() {
  api --header 'Content-Type: application/json' \
    --post-data "{\"id\":\"$2\",\"enabled\":true,\"bind_ip\":\"$3\",\"interval_seconds\":60}" \
    "$1/keepalive/rules" >/dev/null || fail "could not save rule $2"
}

expect() {
  local rules
  rules="$(api "$1/keepalive")" || fail "could not read the rules"
  jq -e "$2" <<< "$rules" >/dev/null || {
    jq -c '.data.rules[] | {id: .rule.id, state, lock_reason}' <<< "$rules" >&2
    fail "$3"
  }
}

two_exits='[.data.rules[] | select(.rule.bind_ip // "" | startswith("192.0.2."))]
  | length == 2 and all(.rule.enabled and (has("lock_reason") | not))'

volume="$(docker volume create)"
start
[ "$(docker exec "$container" awk '/^Uid:/ {print $2}' /proc/1/status)" != 0 ] || fail "ipgw-web runs as root"
# The built-in default-route rule overlaps every exit in other processes.
api --header 'Content-Type: application/json' \
  --post-data '{"id":"default","enabled":false,"interval_seconds":60}' "$base/keepalive/rules" >/dev/null
add_rule "$base" first 192.0.2.1
add_rule "$base" second 192.0.2.2
expect "$base" "$two_exits" "two different exits must both be scheduled"

# A separate process with its own configuration still honors the same locks.
docker exec --detach "$container" su-exec 1000:1000 env IPGW_CONFIG=/tmp/other/config.yaml \
  ipgw-web --keepalive --listen 127.0.0.1:19235
wait_ready "$second"
add_rule "$second" same 192.0.2.1
expect "$second" '.data.rules[] | select(.rule.id == "same") | .lock_reason == "busy"' \
  "another process must not share an occupied exit"
add_rule "$second" free 192.0.2.3
expect "$second" '.data.rules[] | select(.rule.id == "free") | has("lock_reason") | not' \
  "another process must still get an unused exit"

# Recreate the container on the same volume. The new container gets a new ID.
remove_container
start
expect "$base" "$two_exits" "enabled rules must resume after the container is recreated"
echo "Reconnect locks work for the default container user."
