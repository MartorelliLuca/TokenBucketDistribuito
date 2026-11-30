#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

GATEWAY_REPLICAS="${1:-2}"

if ! [[ "$GATEWAY_REPLICAS" =~ ^[1-9][0-9]*$ ]]; then
    echo "Errore: il numero di repliche deve essere un intero positivo."
    exit 1
fi

echo "==> Avvio ambiente Docker..."
echo "==> Repliche Gateway: $GATEWAY_REPLICAS"

docker compose up -d --build \
    --scale "gateway=$GATEWAY_REPLICAS"

echo "==> Servizi avviati."

docker compose ps


# Per avviare:
# ./scripts/up.sh   -> Avvia due repliche Gateway (default)
# ./scripts/up.sh 3 -> Avvia tre repliche Gateway