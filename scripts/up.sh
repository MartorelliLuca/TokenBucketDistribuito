#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

GATEWAY_REPLICAS="${1:-2}"
MANAGER_REPLICAS="${2:-3}"

# Verifica dei parametri.
if ! [[ "$GATEWAY_REPLICAS" =~ ^[1-9][0-9]*$ ]]; then
    echo "Errore: il numero di Gateway deve essere un intero positivo."
    exit 1
fi

if ! [[ "$MANAGER_REPLICAS" =~ ^[1-3]$ ]]; then
    echo "Errore: il numero di Manager deve essere compreso tra 1 e 3."
    exit 1
fi

# Costruisce la lista dei Manager da avviare.
MANAGER_SERVICES=()
MANAGERS=""

for ((i = 1; i <= MANAGER_REPLICAS; i++)); do
    MANAGER_ID="manager-$i"

    MANAGER_SERVICES+=("$MANAGER_ID")

    if [[ -n "$MANAGERS" ]]; then
        MANAGERS+=","
    fi

    MANAGERS+="$MANAGER_ID=$MANAGER_ID:50051"
done

export MANAGERS

echo "==> Avvio ambiente Docker..."
echo "==> Repliche Gateway: $GATEWAY_REPLICAS"
echo "==> Numero Manager: $MANAGER_REPLICAS"
echo "==> Configurazione Manager: $MANAGERS"

# Ferma eventuali Manager non più selezionati
# e quelli della precedente configurazione.
docker compose stop manager-1 manager-2 manager-3

# Avvia i Manager selezionati e gli altri servizi.
docker compose up -d --build \
    --scale "gateway=$GATEWAY_REPLICAS" \
    "${MANAGER_SERVICES[@]}" \
    gateway nginx alerting rabbitmq

echo "==> Servizi avviati."

docker compose ps


# Per avviare:
# 2 Gateway e 3 Manager (default)
#./scripts/up.sh

# 3 Gateway e 3 Manager
#./scripts/up.sh 3 3

# 2 Gateway e 1 Manager
#./scripts/up.sh 2 1

# 4 Gateway e 2 Manager
#./scripts/up.sh 4 2