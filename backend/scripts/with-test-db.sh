#!/usr/bin/env bash
# Run a command with DATABASE_URL_TEST pointing at a throwaway Postgres.
# Reuses DATABASE_URL_TEST if it is already set (e.g. in CI).
#
#   scripts/with-test-db.sh go test ./...
set -euo pipefail

if [[ -n "${DATABASE_URL_TEST:-}" ]]; then
  exec "$@"
fi

name="pocket-test-pg-$$"
docker run -d --rm --name "$name" \
  -e POSTGRES_USER=pocket -e POSTGRES_PASSWORD=pocket -e POSTGRES_DB=pocket_test \
  -p 127.0.0.1::5432 postgres:16-alpine >/dev/null
trap 'docker stop "$name" >/dev/null 2>&1 || true' EXIT

# Wait for TCP (not just the unix socket, which is up during initdb).
for _ in $(seq 1 60); do
  if docker exec "$name" pg_isready -h 127.0.0.1 -U pocket -d pocket_test >/dev/null 2>&1; then
    break
  fi
  sleep 0.5
done

port="$(docker port "$name" 5432/tcp | head -1 | awk -F: '{print $NF}')"
export DATABASE_URL_TEST="postgres://pocket:pocket@127.0.0.1:${port}/pocket_test?sslmode=disable"
"$@"
