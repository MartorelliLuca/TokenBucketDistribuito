from pathlib import Path

script = r'''#!/usr/bin/env bash
set -Eeuo pipefail

# Esegue le prove A2 con 100 client e refill di 2 token ogni 10 secondi.
# Da eseguire dalla root del repository TokenBucketDistribuito.

CLIENTS=100
REFILL_AMOUNT=2
REFILL_PERIOD_NS=10000000000  # 10 secondi
ENDPOINT="/api/users"
BASE_URL="http://localhost:8080"
OUTPUT_DIR="scripts/perf/results/raw"

# Richieste per client -> capacity del bucket
REQUEST_LEVELS=(10 25 50 100 200 500)
CAPACITIES=(5 12 25 50 100 250)

log() {
    printf '\n[%s] %s\n' "$(date '+%H:%M:%S')" "$*"
}

die() {
    printf 'ERRORE: %s\n' "$*" >&2
    exit 1
}

# Controlli preliminari
command -v docker >/dev/null 2>&1 || die "docker non è installato o non è nel PATH."
command -v date >/dev/null 2>&1 || die "date non è disponibile."
[[ -x "./bin/load-generator" ]] || die "Non trovo ./bin/load-generator (o non è eseguibile)."
[[ -f "docker-compose.yml" || -f "compose.yaml" || -f "compose.yml" ]] \
    || die "Esegui lo script dalla root del repository: file Compose non trovato."

mkdir -p "$OUTPUT_DIR"

# Verifica che il servizio Redis sia raggiungibile.
docker compose exec -T redis redis-cli PING >/dev/null \
    || die "Redis non è raggiungibile tramite docker compose."

clear_redis_buckets() {
    log "Svuoto Redis: elimino tutte le chiavi bucket:*"

    # Esegue scan e DEL direttamente nel container Redis.
    # Non genera un errore se non esistono chiavi da eliminare.
    docker compose exec -T redis sh -c \
        'redis-cli --scan --pattern "bucket:*" | xargs -r redis-cli DEL' \
        >/dev/null

    log "Pulizia Redis completata."
}

create_buckets() {
    local prefix="$1"
    local capacity="$2"
    local client_id
    local last_refill_ns

    log "Creo ${CLIENTS} bucket: capacity=${capacity}, tokens=${capacity}, refill=${REFILL_AMOUNT} ogni 10 secondi."

    for i in $(seq 1 "$CLIENTS"); do
        client_id="${prefix}-${i}"
        last_refill_ns="$(date +%s%N)"

        docker compose exec -T redis redis-cli HSET \
            "bucket:${client_id}" \
            capacity "$capacity" \
            tokens "$capacity" \
            refill_amount "$REFILL_AMOUNT" \
            refill_period_ns "$REFILL_PERIOD_NS" \
            last_refill_ns "$last_refill_ns" \
            refill_remainder 0 \
            >/dev/null
    done

    log "Creati ${CLIENTS} bucket per ${prefix}."
}

verify_buckets() {
    local prefix="$1"
    local capacity="$2"
    local client_id
    local actual
    local expected="${capacity} ${capacity} ${REFILL_AMOUNT} ${REFILL_PERIOD_NS}"

    log "Verifico la configurazione iniziale dei ${CLIENTS} bucket."

    for i in $(seq 1 "$CLIENTS"); do
        client_id="${prefix}-${i}"

        actual="$(
            docker compose exec -T redis redis-cli --raw \
                HMGET "bucket:${client_id}" \
                capacity tokens refill_amount refill_period_ns |
                paste -sd ' ' -
        )"

        printf 'Client %3d: %s\n' "$i" "$actual"

        [[ "$actual" == "$expected" ]] \
            || die "Configurazione non corretta per ${client_id}. Atteso: '${expected}', trovato: '${actual}'."
    done

    log "Verifica completata: tutti i bucket hanno la configurazione attesa."
}

run_test() {
    local requests="$1"
    local capacity="$2"
    local prefix="scalability-A2-${requests}"
    local output="${OUTPUT_DIR}/${prefix}.csv"

    log "============================================================"
    log "Avvio ${prefix}: ${CLIENTS} client, ${requests} richieste/client, capacity ${capacity}"
    log "CSV: ${output}"

    clear_redis_buckets
    create_buckets "$prefix" "$capacity"
    verify_buckets "$prefix" "$capacity"

    log "Eseguo load-generator per ${prefix}."

    ./bin/load-generator \
        --url "$BASE_URL" \
        --endpoint "$ENDPOINT" \
        --clients "$CLIENTS" \
        --requests "$requests" \
        --prefix "$prefix" \
        --output "$output"

    [[ -s "$output" ]] || die "Il test ${prefix} è terminato ma il CSV non esiste o è vuoto: ${output}"

    log "Test ${prefix} completato. CSV salvato in ${output}"
}

main() {
    local index

    for index in "${!REQUEST_LEVELS[@]}"; do
        run_test "${REQUEST_LEVELS[$index]}" "${CAPACITIES[$index]}"
    done

    log "TUTTE LE PROVE A2 SONO STATE ESEGUITE."
    log "Risultati disponibili in: ${OUTPUT_DIR}"
}

main "$@"
'''
path = Path("scripts/perf/run_scalability_A2.sh")
path.write_text(script, encoding="utf-8")
path.chmod(0o755)
print(f"Creato: {path}")
print(f"Dimensione: {path.stat().st_size} byte")
