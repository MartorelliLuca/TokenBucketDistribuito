#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

echo "==> Avvio ambiente Docker..."

docker compose up -d --build
#-d mi permette di avviare i container in background, senza bloccare il terminale
#--build chiede a Compose di costruire le immagini prima dell'avvio, se necessario.

echo "==> Servizi avviati."
docker compose ps
