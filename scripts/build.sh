#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

SERVICE="${1:-}"

if [[ -n "$SERVICE" ]]; then
    docker compose build "$SERVICE"
else
    docker compose build
fi
