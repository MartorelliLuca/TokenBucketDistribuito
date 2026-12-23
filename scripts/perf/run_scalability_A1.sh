#!/usr/bin/env bash
set -Eeuo pipefail

# Esegue le prove A1 con numero di client variabile.
# Ogni configurazione viene eseguita 4 volte.
# Da eseguire dalla root del repository TokenBucketDistribuito.

REPETITIONS=4

REQUESTS=100
CAPACITY=100
REFILL_AMOUNT=0
REFILL_PERIOD="1s"

ENDPOINT="/api/users"
BASE_URL="http://localhost:8080"
OUTPUT_DIR="scripts/perf/results/raw"

# Numero di client concorrenti
CLIENT_LEVELS=(10 25 50 100 200 500 1000)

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

[[ -x "./bin/load-generator" ]] \
    || die "Non trovo ./bin/load-generator (o non è eseguibile)."

[[ -f "docker-compose.yml" || -f "compose.yaml" || -f "compose.yml" ]] \
    || die "Esegui lo script dalla root del repository: file Compose non trovato."

mkdir -p "$OUTPUT_DIR"

# Verifica che il servizio Gateway sia disponibile.
docker compose ps --status running gateway | grep -q gateway \
    || die "Il servizio gateway non risulta attivo."

clear_redis_buckets() {
    log "Pulizia Redis prima della nuova replica."

    # Elimina tutte le chiavi associate ai Token Bucket.
    docker compose exec -T redis sh -c \
        'redis-cli --scan --pattern "bucket:*" | xargs -r redis-cli DEL' \
        >/dev/null

    # Verifica che non siano rimaste chiavi bucket:*.
    local remaining
    remaining="$(
        docker compose exec -T redis \
            redis-cli --scan --pattern "bucket:*"
    )"

    [[ -z "$remaining" ]] \
        || die "Pulizia Redis non riuscita. Sono ancora presenti chiavi bucket:*."

    log "Redis pulito: nessun bucket residuo."
}

create_buckets() {
    local prefix="$1"
    local clients="$2"
    local client_id

    log "Creo ${clients} bucket con capacity=${CAPACITY}, refill=${REFILL_AMOUNT}."

    for i in $(seq 1 "$clients"); do
        client_id="${prefix}-${i}"

        docker compose exec -T --index 1 gateway \
            go run ./cmd/grpc-client create \
            --client-id "$client_id" \
            --capacity "$CAPACITY" \
            --refill-amount "$REFILL_AMOUNT" \
            --refill-period "$REFILL_PERIOD" \
            || die "Errore durante la creazione del bucket ${client_id}."
    done

    log "Creati ${clients} bucket per ${prefix}."
}

verify_buckets() {
    local prefix="$1"
    local clients="$2"
    local client_id
    local actual
    local expected="${CAPACITY} ${CAPACITY} ${REFILL_AMOUNT}"

    log "Verifico i bucket appena creati."

    for i in $(seq 1 "$clients"); do
        client_id="${prefix}-${i}"

        actual="$(
            docker compose exec -T redis redis-cli --raw \
                HMGET "bucket:${client_id}" \
                capacity tokens refill_amount |
                paste -sd ' ' -
        )"

        [[ "$actual" == "$expected" ]] \
            || die "Configurazione non corretta per ${client_id}. Atteso '${expected}', trovato '${actual}'."
    done

    log "Verifica completata: tutti i bucket sono configurati correttamente."
}

run_test() {
    local clients="$1"
    local repetition="$2"

    local prefix="scalability-A1-${clients}-run${repetition}"
    local output="${OUTPUT_DIR}/${prefix}.csv"

    log "============================================================"
    log "Configurazione A1: ${clients} client"
    log "Simulazione: ${repetition}/${REPETITIONS}"
    log "Richieste per client: ${REQUESTS}"
    log "Capacity: ${CAPACITY}"
    log "CSV: ${output}"
    log "============================================================"
    

    # Ogni simulazione parte da uno stato indipendente.
    clear_redis_buckets

    # Crea un bucket per ciascun client.
    create_buckets "$prefix" "$clients"

    # Verifica i bucket.
    verify_buckets "$prefix" "$clients"

    # Esegue il test di carico.
    log "Avvio load-generator per ${prefix}."

    ./bin/load-generator \
        --url "$BASE_URL" \
        --endpoint "$ENDPOINT" \
        --clients "$clients" \
        --requests "$REQUESTS" \
        --prefix "$prefix" \
        --output "$output"

    # Controlla che il CSV sia stato generato.
    [[ -s "$output" ]] \
        || die "Il CSV non esiste o è vuoto: ${output}"

    log "Simulazione ${repetition}/${REPETITIONS} completata."
    log "CSV salvato in: ${output}"
}

main() {
    local clients
    local repetition
    local total_configurations="${#CLIENT_LEVELS[@]}"

    log "INIZIO TEST A1"
    log "Configurazioni: ${total_configurations}"
    log "Ripetizioni per configurazione: ${REPETITIONS}"
    log "Simulazioni totali: $((total_configurations * REPETITIONS))"

    for clients in "${CLIENT_LEVELS[@]}"; do

        log "############################################################"
        log "CONFIGURAZIONE: ${clients} CLIENT"
        log "############################################################"

        for repetition in $(seq 1 "$REPETITIONS"); do
            run_test "$clients" "$repetition"
        done
    done

    log "============================================================"
    log "TUTTE LE PROVE A1 SONO STATE ESEGUITE."
    log "Configurazioni: ${total_configurations}"
    log "Ripetizioni per configurazione: ${REPETITIONS}"
    log "Simulazioni completate: $((total_configurations * REPETITIONS))"
    log "Risultati disponibili in: ${OUTPUT_DIR}"
    log "============================================================"
}

main "$@"