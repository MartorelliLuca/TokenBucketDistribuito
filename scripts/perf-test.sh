#!/usr/bin/env bash

set -euo pipefail

CONCURRENCIES=(10 50 100 200 500)
REPETITIONS=5
CAPACITY=100

mkdir -p results

RAW_DIR="results/performance"
mkdir -p "$RAW_DIR"

SUMMARY="$RAW_DIR/summary.csv"

echo "concurrency,run,requests,duration_s,throughput_rps,min_ms,avg_ms,max_ms,p50_ms,p95_ms,p99_ms,http_200,http_429,http_503,other,tokens_remaining,correct" > "$SUMMARY"

echo "=========================================="
echo " TOKEN BUCKET - PERFORMANCE TEST"
echo "=========================================="

for concurrency in "${CONCURRENCIES[@]}"; do

    for run in $(seq 1 "$REPETITIONS"); do

        client_id="perf-${concurrency}-r${run}"
        output="$RAW_DIR/${client_id}.txt"

        echo
        echo "------------------------------------------"
        echo "Concorrenza: $concurrency | Run: $run/$REPETITIONS"
        echo "Client: $client_id"
        echo "------------------------------------------"

        # 1. Creazione bucket
        docker compose exec -T --index 1 gateway \
            go run ./cmd/grpc-client create \
            --client-id "$client_id" \
            --capacity "$CAPACITY" \
            --refill-amount 0 \
            --refill-period 0s

        # 2. Verifica stato iniziale
        initial_tokens=$(
            docker compose exec -T redis \
            redis-cli --raw HGET "bucket:$client_id" tokens
        )

        if [[ "$initial_tokens" != "$CAPACITY" ]]; then
            echo "ERRORE: bucket non inizializzato correttamente."
            exit 1
        fi

        # 3. Invio richieste concorrenti
        start_ns=$(date +%s%N)

        seq 1 "$concurrency" | xargs -P "$concurrency" -I {} sh -c '
            curl -sS -o /dev/null \
                -w "%{http_code} %{time_total}\n" \
                -H "X-Client-ID: '"$client_id"'" \
                http://localhost:8080/api/users
        ' > "$output"

        end_ns=$(date +%s%N)

        # 4. Durata complessiva
        duration=$(python3 -c \
            "print(($end_ns - $start_ns) / 1_000_000_000)")

        # 5. Verifica Redis finale
        remaining_tokens=$(
            docker compose exec -T redis \
            redis-cli --raw HGET "bucket:$client_id" tokens
        )

        # 6. Calcolo metriche e salvataggio CSV
        python3 - "$output" "$concurrency" "$run" \
            "$duration" "$remaining_tokens" "$SUMMARY" <<'PY'

import sys
import csv
import math
from pathlib import Path

filename = sys.argv[1]
concurrency = int(sys.argv[2])
run = int(sys.argv[3])
duration = float(sys.argv[4])
tokens = int(sys.argv[5])
summary = sys.argv[6]

statuses = []
latencies = []

with open(filename) as f:
    for line in f:
        fields = line.split()
        if len(fields) != 2:
            continue
        statuses.append(int(fields[0]))
        latencies.append(float(fields[1]) * 1000)

count = len(statuses)

if count:
    ordered = sorted(latencies)

    def percentile(p):
        index = max(0, math.ceil(p * count) - 1)
        return ordered[index]

    minimum = min(ordered)
    average = sum(ordered) / count
    maximum = max(ordered)

    p50 = percentile(0.50)
    p95 = percentile(0.95)
    p99 = percentile(0.99)
else:
    minimum = average = maximum = p50 = p95 = p99 = 0

http_200 = statuses.count(200)
http_429 = statuses.count(429)
http_503 = statuses.count(503)
other = count - http_200 - http_429 - http_503

expected_200 = min(concurrency, 100)
expected_429 = max(concurrency - 100, 0)
expected_tokens = max(100 - concurrency, 0)

correct = (
    count == concurrency
    and http_200 == expected_200
    and http_429 == expected_429
    and http_503 == 0
    and other == 0
    and tokens == expected_tokens
)

throughput = count / duration if duration > 0 else 0

row = [
    concurrency, run, count,
    round(duration, 6),
    round(throughput, 2),
    round(minimum, 3),
    round(average, 3),
    round(maximum, 3),
    round(p50, 3),
    round(p95, 3),
    round(p99, 3),
    http_200, http_429, http_503, other,
    tokens,
    "YES" if correct else "NO"
]

with open(summary, "a", newline="") as f:
    csv.writer(f).writerow(row)

print(f"Richieste ricevute: {count}/{concurrency}")
print(f"Durata totale:      {duration:.4f} s")
print(f"Throughput:         {throughput:.2f} req/s")
print(f"Latenza media:      {average:.3f} ms")
print(f"Latenza p50:        {p50:.3f} ms")
print(f"Latenza p95:        {p95:.3f} ms")
print(f"Latenza p99:        {p99:.3f} ms")
print(f"Latenza massima:    {maximum:.3f} ms")
print(f"HTTP 200:           {http_200}")
print(f"HTTP 429:           {http_429}")
print(f"HTTP 503:           {http_503}")
print(f"Altri codici:       {other}")
print(f"Token Redis:        {tokens}")
print(f"Verifica:           {'SUPERATA' if correct else 'FALLITA'}")

PY

    done
done

echo
echo "=========================================="
echo " TEST COMPLETATI"
echo "=========================================="
echo "Risultati: $SUMMARY"
