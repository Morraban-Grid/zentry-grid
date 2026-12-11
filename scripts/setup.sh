#!/usr/bin/env bash
# Prepares the local environment: creates .env, a database password and the
# token signing key. Existing values are never overwritten.
set -euo pipefail
cd "$(dirname "$0")/.."

[ -f .env ] || cp .env.example .env
chmod 600 .env

if ! grep -q '^POSTGRES_PASSWORD=.' .env; then
  password="$(openssl rand -hex 24)"
  sed -i.bak '/^POSTGRES_PASSWORD=/d' .env && rm .env.bak
  [ -z "$(tail -c 1 .env)" ] || echo >> .env
  echo "POSTGRES_PASSWORD=${password}" >> .env
fi

mkdir -p keys
chmod 700 keys
if [ ! -f keys/jwt.pem ]; then
  openssl genrsa -out keys/jwt.pem 2048 2>/dev/null
  # Readable by the container user; the directory above keeps other host users out.
  chmod 644 keys/jwt.pem
fi

echo "Local environment ready."
