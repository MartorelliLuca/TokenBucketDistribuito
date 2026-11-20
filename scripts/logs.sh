#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

SERVICE="${1:-}"

#mostra i log di tutti i servizi
if [[ -n "$SERVICE" ]]; then
    docker compose logs -f "$SERVICE"
else
    docker compose logs -f
fi
