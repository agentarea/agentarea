#!/usr/bin/env bash
# Walks the README's quickstart the way a newcomer does: runs install.sh from
# this checkout with the released images, waits for the stack, signs up, reads
# the verification code from the mail catcher and calls the API as that user.
#
# Starts containers with fixed names and ports: run it on a machine with no
# other AgentArea stack (CI does).
set -euo pipefail

repo=$(cd "$(dirname "$0")/.." && pwd)
home="${AGENTAREA_HOME:-$(mktemp -d)/agentarea}"

compose() {
  COMPOSE_PROJECT_NAME=agentarea docker compose --env-file "$home/.env" -f "$home/docker-compose.yaml" "$@"
}

fail() {
  echo "::error::$*"
  compose ps -a || true
  compose logs --tail=60 || true
  exit 1
}

wait_for() { # name, url
  for _ in $(seq 1 100); do
    curl -sf -o /dev/null "$2" && { echo "ok: $1"; return; }
    sleep 3
  done
  fail "$1 did not answer at $2"
}

AGENTAREA_RAW_BASE="file://$repo" AGENTAREA_HOME="$home" AGENTAREA_YES=1 \
  sh "$repo/scripts/install.sh" || fail "install.sh failed"

wait_for "API" http://localhost:8000/health
wait_for "Kratos" http://localhost:4433/health/ready
wait_for "web app" http://localhost:3000/auth/login

for _ in $(seq 1 60); do
  [ "$(docker inspect -f '{{.State.Health.Status}}' agentarea-worker)" = healthy ] && worker=1 && break
  sleep 3
done
[ -n "${worker:-}" ] || fail "the worker is not healthy"
echo "ok: worker"

email="quickstart-$RANDOM@example.com"
flow=$(curl -sf http://localhost:4433/self-service/registration/api | jq -r .ui.action)
signup=$(curl -s -H 'Content-Type: application/json' "$flow" -d "$(jq -n --arg e "$email" --arg p "$(openssl rand -hex 16)" \
  '{method: "password", password: $p, traits: {email: $e, name: {first: "Quick", last: "Start"}}}')")
session=$(jq -r '.session_token // empty' <<<"$signup")
[ -n "$session" ] || fail "sign-up gave no session: $signup"
echo "ok: sign-up"

jwt=$(curl -sf -H "X-Session-Token: $session" \
  'http://localhost:4433/sessions/whoami?tokenize_as=agentarea_jwt' | jq -r .tokenized)
curl -sf -H "Authorization: Bearer $jwt" http://localhost:8000/v1/workspaces >/dev/null \
  || fail "the API refuses a user who just signed up"
echo "ok: API call as the new user"

for _ in $(seq 1 20); do
  curl -sf http://localhost:8025/api/v1/messages | jq -e --arg e "$email" \
    'any(.messages[]; any(.To[]; .Address == $e))' >/dev/null && mail=1 && break
  sleep 3
done
[ -n "${mail:-}" ] || fail "the verification mail did not reach http://localhost:8025"
echo "ok: verification mail"
