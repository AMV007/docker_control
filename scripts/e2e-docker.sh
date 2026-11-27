#!/bin/sh
set -eu
umask 077

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$ROOT"

REGISTRY_PORT=${DOCKUP_E2E_REGISTRY_PORT:-5001}
APP_PORT=${DOCKUP_E2E_APP_PORT:-18080}
PORT=${DOCKUP_E2E_PORT:-8097}
PASSWORD=${DOCKUP_E2E_PASSWORD:-dockup-e2e-password}
REGISTRY="localhost:$REGISTRY_PORT"
IMAGE="$REGISTRY/dockup-e2e/app:latest"
APP=dockup-e2e-app
IDLE=dockup-e2e-idle
VOLUME=dockup-e2e-data
REGISTRY_CONTAINER=dockup-e2e-registry
TMP=$(mktemp -d "${TMPDIR:-/tmp}/dockup-e2e.XXXXXX")
COOKIES="$TMP/cookies"
SERVER_PID=

fail() {
  echo "e2e-docker: $*" >&2
  exit 1
}

cleanup() {
  if [ -n "$SERVER_PID" ]; then
    kill "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  docker rm -f "$APP" "$IDLE" "$REGISTRY_CONTAINER" >/dev/null 2>&1 || true
  docker volume rm "$VOLUME" >/dev/null 2>&1 || true
  rm -rf "$TMP"
}
trap cleanup EXIT INT TERM

need() {
  command -v "$1" >/dev/null 2>&1 || fail "required command not found: $1"
}

wait_http() {
  url=$1
  label=$2
  i=0
  until curl -fsS "$url" >/dev/null 2>&1; do
    i=$((i + 1))
    [ "$i" -le 30 ] || fail "timed out waiting for $label"
    sleep 1
  done
}

api() {
  method=$1
  path=$2
  body=${3:-}
  if [ -n "$body" ]; then
    curl -fsS -b "$COOKIES" -c "$COOKIES" -X "$method" \
      -H 'Content-Type: application/json' -H 'X-DockUp-Request: 1' \
      -d "$body" "http://127.0.0.1:$PORT$path"
  else
    curl -fsS -b "$COOKIES" -c "$COOKIES" -X "$method" \
      -H 'X-DockUp-Request: 1' "http://127.0.0.1:$PORT$path"
  fi
}

wait_run() {
  run_id=$1
  i=0
  while [ "$i" -lt 60 ]; do
    body=$(api GET "/api/runs/$run_id") || fail "could not read run $run_id"
    state=$(printf '%s' "$body" | sed -n 's/.*"state":"\([^"]*\)".*/\1/p')
    case "$state" in
      running)
        ;;
      finished|failed)
        printf '%s' "$body"
        return 0
        ;;
      *)
        fail "unexpected run state for $run_id: $body"
        ;;
    esac
    sleep 1
    i=$((i + 1))
  done
  fail "run $run_id timed out"
}

need docker
need curl
need make
docker info >/dev/null 2>&1 || fail "Docker daemon is not reachable"

echo "e2e-docker: cleaning previous test resources"
docker rm -f "$APP" "$IDLE" "$REGISTRY_CONTAINER" >/dev/null 2>&1 || true
docker volume rm "$VOLUME" >/dev/null 2>&1 || true

echo "e2e-docker: starting local registry"
docker run -d --name "$REGISTRY_CONTAINER" -p "127.0.0.1:$REGISTRY_PORT:5000" registry:2 >/dev/null
wait_http "http://127.0.0.1:$REGISTRY_PORT/v2/" "the local registry"

make build >/dev/null

mkdir -p "$TMP/v1" "$TMP/v2"
cat >"$TMP/v1/Dockerfile" <<'DOCKERFILE'
FROM busybox:1.36
ENV DOCKUP_E2E_VERSION=1
HEALTHCHECK --interval=1s --timeout=1s --retries=3 CMD true
CMD ["sleep", "3600"]
DOCKERFILE
cat >"$TMP/v2/Dockerfile" <<'DOCKERFILE'
FROM busybox:1.36
ENV DOCKUP_E2E_VERSION=2
HEALTHCHECK --interval=1s --timeout=1s --retries=3 CMD true
CMD ["sleep", "3600"]
DOCKERFILE

echo "e2e-docker: publishing version 1"
docker build -q -t "$IMAGE" "$TMP/v1" >/dev/null
docker push -q "$IMAGE" >/dev/null
docker rmi "$IMAGE" >/dev/null 2>&1 || true
docker pull -q "$IMAGE" >/dev/null

docker run -d --name "$APP" --restart unless-stopped \
  --label dockup.enable=true -e KEEP=me \
  -p "127.0.0.1:$APP_PORT:80" -v "$VOLUME:/data" "$IMAGE" >/dev/null
docker run -d --name "$IDLE" --restart unless-stopped \
  --label dockup.enable=false "$IMAGE" >/dev/null

OLD_IMAGE=$(docker inspect -f '{{.Image}}' "$APP")

echo "e2e-docker: publishing version 2"
docker build -q -t "$IMAGE" "$TMP/v2" >/dev/null
docker push -q "$IMAGE" >/dev/null

echo "e2e-docker: starting DockUp on :$PORT"
./build/dockup --port "$PORT" --data "$TMP/dockup.db" >"$TMP/dockup.log" 2>&1 &
SERVER_PID=$!
wait_http "http://127.0.0.1:$PORT/api/health" "DockUp"

curl -fsS -c "$COOKIES" -H 'Content-Type: application/json' -H 'X-DockUp-Request: 1' \
  -d "{\"password\":\"$PASSWORD\"}" "http://127.0.0.1:$PORT/api/setup" >/dev/null
api PATCH "/api/containers/$APP" '{"autoUpdate":true}' >/dev/null

echo "e2e-docker: checking the test container"
check=$(api POST "/api/containers/$APP/check")
check_id=$(printf '%s' "$check" | sed -n 's/.*"id":"\([^"]*\)".*/\1/p')
[ -n "$check_id" ] || fail "check run did not return an id"
check_result=$(wait_run "$check_id")
printf '%s' "$check_result" | grep -q '"state":"finished"' || fail "check run failed: $check_result"

echo "e2e-docker: updating the test container"
update=$(api POST "/api/containers/$APP/update")
update_id=$(printf '%s' "$update" | sed -n 's/.*"id":"\([^"]*\)".*/\1/p')
[ -n "$update_id" ] || fail "update run did not return an id"
update_result=$(wait_run "$update_id")
printf '%s' "$update_result" | grep -q '"updated":1' || fail "update did not report one updated container: $update_result"

NEW_IMAGE=$(docker inspect -f '{{.Image}}' "$APP")
[ "$NEW_IMAGE" != "$OLD_IMAGE" ] || fail "container image ID did not change"

docker inspect -f '{{range .Config.Env}}{{println .}}{{end}}' "$APP" | grep -qx 'DOCKUP_E2E_VERSION=2' \
  || fail "new container does not run image version 2"
docker inspect -f '{{range .Config.Env}}{{println .}}{{end}}' "$APP" | grep -qx 'KEEP=me' \
  || fail "custom environment was not preserved"
[ "$(docker inspect -f '{{index .Config.Labels "dockup.enable"}}' "$APP")" = true ] \
  || fail "labels were not preserved"
[ "$(docker inspect -f '{{(index (index .HostConfig.PortBindings "80/tcp") 0).HostPort}}' "$APP")" = "$APP_PORT" ] \
  || fail "port bindings were not preserved"
[ "$(docker inspect -f '{{range .Mounts}}{{if eq .Destination "/data"}}{{.Name}}{{end}}{{end}}' "$APP")" = "$VOLUME" ] \
  || fail "named volume was not preserved"
[ "$(docker inspect -f '{{.Image}}' "$IDLE")" = "$OLD_IMAGE" ] \
  || fail "an unselected container was updated"

history=$(api GET "/api/history?container=$APP&limit=10")
printf '%s' "$history" | grep -q '"status":"success"' || fail "successful update is missing from history"

echo "e2e-docker: passed"
