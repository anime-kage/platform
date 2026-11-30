#!/usr/bin/env bash
# Zero-downtime swap of one Compose service: start the new copy next to the
# old one, move traffic only once it is healthy, then stop the old one.
#
#   scripts/rollout.sh <service>            (build the image first)
#
#   COMPOSE        the compose command for the stack, e.g.
#                  "docker compose -p anime-kage-staging -f docker-compose.staging.yml --env-file .env.staging"
#   MEDIA_GUARD_DB compose service of the database, for the backend only (see below)
#
# How traffic moves: nginx reaches the service by name and spreads requests over
# every copy behind that name, retrying on the other when one refuses. Its DNS
# cache is 10 seconds, so the script waits that long after the new copy is
# healthy before stopping the old one; by then nginx knows both.
#
# The backend also runs the video worker, which requeues every "running" job at
# startup. With two copies alive that would requeue a job the old copy is still
# encoding, so for the backend (MEDIA_GUARD_DB set) the swap waits until no job
# is running, and afterwards requeues any job left "running" with no encoder
# behind it (one the old copy grabbed during the overlap).
#
# If the new copy never turns healthy it is removed and the old one keeps
# serving: a failed deploy leaves the site as it was.
set -euo pipefail

SERVICE="${1:?usage: rollout.sh <service>}"
: "${COMPOSE:?set COMPOSE to the docker compose command for this stack}"
HEALTH_TIMEOUT="${HEALTH_TIMEOUT:-120}"
DNS_WAIT="${DNS_WAIT:-12}"                 # nginx resolver valid=10s, plus margin
STOP_GRACE="${STOP_GRACE:-130}"            # in-flight requests may finish; the backend drains up to 2 min (SHUTDOWN_TIMEOUT)
MEDIA_WAIT_TIMEOUT="${MEDIA_WAIT_TIMEOUT:-1200}"

log() { printf '%s  %s\n' "$(date +%T)" "$*"; }
psql_q() { $COMPOSE exec -T "$MEDIA_GUARD_DB" sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -At' <<<"$1"; }

mapfile -t OLD < <($COMPOSE ps -q "$SERVICE")
if [ "${#OLD[@]}" -ne 1 ]; then
  log "expected exactly one running $SERVICE, found ${#OLD[@]}; not touching it"; exit 1
fi
old="${OLD[0]}"
log "$SERVICE: old copy $(docker inspect -f '{{.Name}}' "$old" | tr -d /)"

if [ -n "${MEDIA_GUARD_DB:-}" ]; then
  waited=0
  while :; do
    running=$(psql_q "SELECT count(*) FROM releases WHERE hardsub_state = 'running' OR remux_state = 'running';")
    [ "$running" = "0" ] && break
    if [ "$waited" -ge "$MEDIA_WAIT_TIMEOUT" ]; then
      log "a video job is still running after ${waited}s; not swapping now"; exit 1
    fi
    log "waiting for $running running video job(s) to finish..."
    sleep 10; waited=$((waited + 10))
  done
fi

$COMPOSE up -d --no-deps --no-recreate --scale "$SERVICE=2" "$SERVICE" >/dev/null 2>&1
new=$($COMPOSE ps -q "$SERVICE" | grep -v "^$old" | head -1)
if [ -z "$new" ]; then log "new copy did not start"; exit 1; fi
log "new copy $(docker inspect -f '{{.Name}}' "$new" | tr -d /) started, waiting for it to be healthy"

abandon() {
  log "$1; removing it, the old one keeps serving"
  docker logs --tail 5 "$new" 2>&1 | sed 's/^/    new copy: /'
  docker rm -f "$new" >/dev/null
  $COMPOSE up -d --no-deps --no-recreate --scale "$SERVICE=1" "$SERVICE" >/dev/null 2>&1 || true
  exit 1
}
waited=0
until [ "$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' "$new")" = healthy ]; do
  # A copy that crashed on start will not come good by waiting: fail now.
  read -r restarts status < <(docker inspect -f '{{.RestartCount}} {{.State.Status}}' "$new")
  if [ "$restarts" -gt 0 ] || [ "$status" = exited ] || [ "$status" = dead ]; then
    abandon "new copy crashed on start (status $status, restarts $restarts)"
  fi
  [ "$waited" -ge "$HEALTH_TIMEOUT" ] && abandon "new copy not healthy after ${waited}s"
  sleep 2; waited=$((waited + 2))
done
log "new copy healthy after ${waited}s; giving nginx ${DNS_WAIT}s to see it"
sleep "$DNS_WAIT"

log "stopping the old copy (up to ${STOP_GRACE}s for requests in flight)"
docker stop -t "$STOP_GRACE" "$old" >/dev/null
docker rm "$old" >/dev/null

if [ -n "${MEDIA_GUARD_DB:-}" ]; then
  if ! docker exec "$new" pgrep ffmpeg >/dev/null 2>&1; then
    n=$(psql_q "WITH a AS (UPDATE releases SET hardsub_state = 'queued' WHERE hardsub_state = 'running' RETURNING 1),
                     b AS (UPDATE releases SET remux_state = 'queued' WHERE remux_state = 'running' RETURNING 1)
                SELECT (SELECT count(*) FROM a) + (SELECT count(*) FROM b);")
    [ "$n" != "0" ] && log "requeued $n video job(s) the old copy left behind"
  fi
fi

# The old copy's address is free again, and Docker hands a freed address to
# the next container that starts. A backend started right after a frontend swap
# got the frontend's old address while nginx still had it cached as "frontend",
# so for a few seconds page loads went to the backend and came back 404 (42 of
# them in the 26 Sep test). Waiting out nginx's cache here means our own next
# swap can never do that.
log "waiting ${DNS_WAIT}s for nginx to forget the old copy's address"
sleep "$DNS_WAIT"

$COMPOSE up -d --no-deps --no-recreate --scale "$SERVICE=1" "$SERVICE" >/dev/null 2>&1
log "$SERVICE swapped: now $(docker inspect -f '{{.Name}}' "$new" | tr -d /), $(docker inspect -f '{{.Config.Image}}' "$new")"
