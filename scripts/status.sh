#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

echo "==> Stato dei container:"
docker compose ps

echo
echo "==> Volumi del progetto:"
docker volume ls --filter label=com.docker.compose.project
