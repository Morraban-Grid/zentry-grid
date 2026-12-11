#!/usr/bin/env bash
# Runs all tests against the PostgreSQL and Redis containers.
set -euo pipefail
cd "$(dirname "$0")/.."

./scripts/setup.sh
docker compose up -d --wait postgres redis
password="$(sed -n 's/^POSTGRES_PASSWORD=//p' .env)"
TEST_DATABASE_URL="postgres://zentry:${password}@127.0.0.1:55432/zentry?sslmode=disable" \
TEST_REDIS_URL="redis://127.0.0.1:56379/1" \
  go test ./... "$@"
