#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

echo "==> Riavvio dei servizi..."

docker compose restart

echo "==> Riavvio completato."
docker compose ps
