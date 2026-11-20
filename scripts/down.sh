#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

echo "==> Arresto dei servizi Docker..."

docker compose down
#non elimina i volumi nominati. Le cache Go rimangono disponibili.
#per eliminarli dovrei mettere -v (attenzione perché cancella anche i dati persistenti)

echo "==> Servizi arrestati."
