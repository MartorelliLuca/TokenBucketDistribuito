#!/usr/bin/env bash
set -Eeuo pipefail

# Esegue le prove A2 con 100 client e refill di 2 token ogni 10 secondi.
# Ogni configurazione viene eseguita 4 volte.
# Da eseguire dalla root del repository TokenBucketDistribuito.

CLIENTS=100
REPETITIONS=4

REFILL_AMOUNT=2
REFILL_PERIOD_NS=10000000000  # 10 secondi

ENDPOINT="/api/users"
BASE_URL="http://localhost:8080"
OUTPUT_DIR="scripts/perf/results/raw"

# Richieste per client -> capacity del bucket
REQUEST_LEVELS=(10 100 500 1000 10000 100000)
CAPACITIES=(5 50 250 500 5000 50000)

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

# Verifica che Redis sia raggiungibile.
docker compose exec -T redis redis-cli PING >/dev/null \
    || die "Redis non è raggiungibile tramite docker compose."

clear_redis_buckets() {
    log "Svuoto Redis: elimino tutte le chiavi bucket:*"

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

    log "Verifico la configurazione iniziale dei bucket."

    for i in $(seq 1 "$CLIENTS"); do
        client_id="${prefix}-${i}"

        actual="$(
            docker compose exec -T redis redis-cli --raw \
                HMGET "bucket:${client_id}" \
                capacity tokens refill_amount refill_period_ns |
                paste -sd ' ' -
        )"

        [[ "$actual" == "$expected" ]] \
            || die "Configurazione non corretta per ${client_id}. Atteso: '${expected}', trovato: '${actual}'."
    done

    log "Verifica completata: tutti i bucket hanno la configurazione attesa."
}

run_test() {
    local requests="$1"
    local capacity="$2"
    local repetition="$3"

    # Identificativo univoco per ciascuna simulazione.
    local prefix="scalability-A2-${requests}-run${repetition}"
    local output="${OUTPUT_DIR}/${prefix}.csv"

    log "============================================================"
    log "Configurazione: ${requests} richieste/client"
    log "Simulazione: ${repetition}/${REPETITIONS}"
    log "Client: ${CLIENTS}"
    log "Capacity: ${capacity}"
    log "CSV: ${output}"
    log "============================================================"

    # Evita di sovrascrivere accidentalmente un risultato precedente.
    [[ ! -e "$output" ]] \
        || die "Il CSV esiste già: ${output}. Spostalo o eliminalo prima di continuare."

    # Ogni simulazione parte da Redis pulito.
    clear_redis_buckets

    # Ricrea i bucket per questa specifica simulazione.
    create_buckets "$prefix" "$capacity"

    # Verifica la configurazione iniziale.
    verify_buckets "$prefix" "$capacity"

    # Avvia il load generator.
    log "Avvio load-generator: ${prefix}"

    ./bin/load-generator \
        --url "$BASE_URL" \
        --endpoint "$ENDPOINT" \
        --clients "$CLIENTS" \
        --requests "$requests" \
        --prefix "$prefix" \
        --output "$output"

    # Verifica che il CSV sia stato effettivamente prodotto.
    [[ -s "$output" ]] \
        || die "Il test ${prefix} è terminato ma il CSV non esiste o è vuoto: ${output}"

    log "Simulazione ${repetition}/${REPETITIONS} completata."
    log "CSV salvato in: ${output}"
}

main() {
    local index
    local repetition
    local total_configurations="${#REQUEST_LEVELS[@]}"

    log "INIZIO TEST A2"
    log "Configurazioni: ${total_configurations}"
    log "Ripetizioni per configurazione: ${REPETITIONS}"
    log "Simulazioni totali: $((total_configurations * REPETITIONS))"

    for index in "${!REQUEST_LEVELS[@]}"; do

        log "############################################################"
        log "CONFIGURAZIONE $((index + 1))/${total_configurations}"
        log "Richieste/client: ${REQUEST_LEVELS[$index]}"
        log "Capacity: ${CAPACITIES[$index]}"
        log "############################################################"

        for repetition in $(seq 1 "$REPETITIONS"); do
            run_test \
                "${REQUEST_LEVELS[$index]}" \
                "${CAPACITIES[$index]}" \
                "$repetition"
        done
    done

    log "============================================================"
    log "TUTTE LE PROVE A2 SONO STATE ESEGUITE."
    log "Configurazioni: ${total_configurations}"
    log "Ripetizioni per configurazione: ${REPETITIONS}"
    log "Simulazioni completate: $((total_configurations * REPETITIONS))"
    log "Risultati disponibili in: ${OUTPUT_DIR}"
    log "============================================================"
}

main "$@"