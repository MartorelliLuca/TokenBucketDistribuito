#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

REMOVE_VOLUMES="${1:-}"

echo "==> Arresto dei servizi Docker..."

case "$REMOVE_VOLUMES" in
    "")
        echo "==> I volumi nominati verranno conservati."
        docker compose down
        ;;
    --volumes|-v)
        echo "==> ATTENZIONE: verranno eliminati anche i volumi."
        docker compose down --volumes
        ;;
    *)
        echo "Uso: $0 [--volumes|-v]"
        exit 1
        ;;
esac

echo "==> Servizi arrestati."
