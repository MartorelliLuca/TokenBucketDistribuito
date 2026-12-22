
from pathlib import Path
import math

import pandas as pd
import matplotlib.pyplot as plt


RAW_DIR = Path("scripts/perf/results/raw")
PLOT_DIR = Path("scripts/perf/results/plots")

PLOT_DIR.mkdir(parents=True, exist_ok=True)

CLIENT_LEVELS = [10, 25, 50, 100, 200, 500, 1000]

NS_TO_MS = 1_000_000


def percentile(series, p):
    """Nearest-rank percentile."""
    values = series.dropna().sort_values()

    if values.empty:
        return float("nan")

    rank = max(1, math.ceil((p / 100) * len(values)))

    return values.iloc[rank - 1]


def safe_percentage(value, total):
    if total == 0:
        return 0.0

    return value / total * 100


def load_a1_results():
    summaries = []

    for clients in CLIENT_LEVELS:

        path = RAW_DIR / f"scalability-A1-{clients}.csv"

        if not path.exists():
            print(f"[SKIP] File non trovato: {path}")
            continue

        print(f"\n[LOAD] {path}")

        df = pd.read_csv(path)

        required = {
            "status_code",
            "latency_ns",
            "authorization_latency_ns",
            "started_at",
            "completed_at",
        }

        missing = required - set(df.columns)

        if missing:
            print(f"[SKIP] Colonne mancanti: {missing}")
            continue

        # --------------------------------------------------
        # Conversione dei tipi
        # --------------------------------------------------

        df["status_code"] = pd.to_numeric(
            df["status_code"], errors="coerce"
        )

        df["latency_ns"] = pd.to_numeric(
            df["latency_ns"], errors="coerce"
        )

        df["authorization_latency_ns"] = pd.to_numeric(
            df["authorization_latency_ns"], errors="coerce"
        )

        df["started_at"] = pd.to_datetime(
            df["started_at"], errors="coerce", utc=True
        )

        df["completed_at"] = pd.to_datetime(
            df["completed_at"], errors="coerce", utc=True
        )

        if "error" not in df.columns:
            df["error"] = ""

        df["error"] = df["error"].fillna("").astype(str)

        # --------------------------------------------------
        # Classificazione degli esiti specifici del progetto
        # --------------------------------------------------

        status = df["status_code"]

        has_http_response = (
            status.notna()
            & status.ge(100)
            & status.le(599)
            & df["error"].eq("")
        )

        http_200 = has_http_response & status.eq(200)
        http_400 = has_http_response & status.eq(400)
        http_429 = has_http_response & status.eq(429)
        http_503 = has_http_response & status.eq(503)

        http_other = (
            has_http_response
            & ~http_200
            & ~http_400
            & ~http_429
            & ~http_503
        )

        transport_error = (
            status.isna()
            | status.eq(0)
            | df["error"].ne("")
        )

        # Conteggi
        total = len(df)

        ok_count = int(http_200.sum())
        bad_request_count = int(http_400.sum())
        too_many_requests_count = int(http_429.sum())
        service_unavailable_count = int(http_503.sum())
        other_http_count = int(http_other.sum())
        transport_errors = int(transport_error.sum())

        # --------------------------------------------------
        # Latenza HTTP
        # --------------------------------------------------

        valid_http_latency = (
            has_http_response
            & df["latency_ns"].notna()
            & df["latency_ns"].ge(0)
        )

        http_ms = (
            df.loc[valid_http_latency, "latency_ns"] / NS_TO_MS
        )

        # --------------------------------------------------
        # Latenza autorizzazione
        # --------------------------------------------------

        # L'header valido deve essere presente e non negativo.
        # Nota: nel CSV attuale un valore 0 non permette di
        # distinguere un header assente da un valore realmente zero.
        # Per questo consideriamo valido solo un valore > 0.
        valid_auth_latency = (
            has_http_response
            & df["authorization_latency_ns"].notna()
            & df["authorization_latency_ns"].gt(0)
        )

        auth_ms = (
            df.loc[valid_auth_latency, "authorization_latency_ns"]
            / NS_TO_MS
        )

        # --------------------------------------------------
        # Conteggio degli esiti
        # --------------------------------------------------

        total = len(df)

        completed_http = int(has_http_response.sum())
        successful = int(http_200.sum())
        bad_request = int(http_400.sum())
        server_errors = int(http_503.sum())
        rejected = int(http_429.sum())
        other_http = int(http_other.sum())

        transport_errors = int(transport_error.sum())

        auth_measurements = int(valid_auth_latency.sum())

        # --------------------------------------------------
        # Analisi degli errori di trasporto
        # --------------------------------------------------

        transport_messages = df.loc[
            transport_error, "error"
        ]

        eof_errors = int(
            transport_messages.str.contains(
                r"\bEOF\b", case=False, regex=True
            ).sum()
        )

        timeout_errors = int(
            transport_messages.str.contains(
                "timeout", case=False, regex=False
            ).sum()
        )

        connection_errors = int(
            transport_messages.str.contains(
                r"connection refused|connection reset|broken pipe",
                case=False,
                regex=True,
            ).sum()
        )

        other_transport_errors = max(
            0,
            transport_errors
            - eof_errors
            - timeout_errors
            - connection_errors,
        )

        # --------------------------------------------------
        # Throughput
        # --------------------------------------------------

        start = df["started_at"].min()
        end = df["completed_at"].max()

        elapsed_seconds = (
            (end - start).total_seconds()
            if pd.notna(start) and pd.notna(end)
            else float("nan")
        )

        valid_elapsed = (
            pd.notna(elapsed_seconds) and elapsed_seconds > 0
        )

        throughput = (
            completed_http / elapsed_seconds
            if valid_elapsed else float("nan")
        )

        # --------------------------------------------------
        # Riepilogo
        # --------------------------------------------------

        summary = {
            "clients": clients,
            "total": total,
            "completed_http": completed_http,

            "http_200": successful,
            "http_400": bad_request,
            "http_429": rejected,
            "http_503": server_errors,
            "http_other": other_http,

            "transport_errors": transport_errors,
            "eof_errors": eof_errors,
            "timeout_errors": timeout_errors,
            "connection_errors": connection_errors,
            "other_transport_errors": other_transport_errors,

            "auth_measurements": auth_measurements,

            "http_200_pct": safe_percentage(successful, total),
            "http_400_pct": safe_percentage(bad_request, total),
            "http_429_pct": safe_percentage(rejected, total),
            "http_503_pct": safe_percentage(server_errors, total),
            "transport_errors_pct": safe_percentage(
                transport_errors, total
            ),

            "throughput": throughput,
            "elapsed_seconds": elapsed_seconds,

            "http_mean_ms": http_ms.mean(),
            "http_p50_ms": percentile(http_ms, 50),
            "http_p95_ms": percentile(http_ms, 95),
            "http_p99_ms": percentile(http_ms, 99),

            "auth_mean_ms": auth_ms.mean(),
            "auth_p50_ms": percentile(auth_ms, 50),
            "auth_p95_ms": percentile(auth_ms, 95),
            "auth_p99_ms": percentile(auth_ms, 99),
        }

        summaries.append(summary)

        # --------------------------------------------------
        # Output dettagliato per ogni esperimento
        # --------------------------------------------------

        print(f"\n========== A1 - {clients} CLIENT ==========")

        print(f"Total requests:       {total}")
        print(f"Completed HTTP:       {completed_http}")

        print(f"HTTP 200:             {successful}")
        print(f"HTTP 400:             {bad_request}")
        print(f"HTTP 429:             {rejected}")
        print(f"HTTP 503:             {server_errors}")
        print(f"Other HTTP:           {other_http}")

        print(f"Transport errors:     {transport_errors}")
        print(f"  EOF:                {eof_errors}")
        print(f"  Timeout:            {timeout_errors}")
        print(f"  Connection errors:  {connection_errors}")
        print(f"  Other:              {other_transport_errors}")

        print(f"\nElapsed:              {elapsed_seconds:.3f} s")
        print(f"HTTP throughput:      {throughput:.2f} req/s")
        print(f"\nHTTP mean:            {summary['http_mean_ms']:.3f} ms")
        print(f"HTTP P50:             {summary['http_p50_ms']:.3f} ms")
        print(f"HTTP P95:             {summary['http_p95_ms']:.3f} ms")
        print(f"HTTP P99:             {summary['http_p99_ms']:.3f} ms")

        print(f"\nAuth measurements:    {auth_measurements}")
        print(f"Auth mean:            {summary['auth_mean_ms']:.3f} ms")
        print(f"Auth P50:             {summary['auth_p50_ms']:.3f} ms")
        print(f"Auth P95:             {summary['auth_p95_ms']:.3f} ms")
        print(f"Auth P99:             {summary['auth_p99_ms']:.3f} ms")

        print("==========================================")

    return pd.DataFrame(summaries)


def plot_metric(
    df,
    columns,
    title,
    ylabel,
    filename,
    log_y=False,
):
    plt.figure(figsize=(10, 6))

    plotted = False

    for column, label in columns:

        if column not in df:
            continue

        if not df[column].notna().any():
            continue

        plt.plot(
            df["clients"],
            df[column],
            marker="o",
            linewidth=2,
            label=label,
        )

        plotted = True

    if not plotted:
        plt.close()
        print(f"[SKIP PLOT] Nessun dato valido per {filename}")
        return

    plt.xscale("log")
    plt.title(title)
    plt.xlabel("Numero di client concorrenti")
    plt.ylabel(ylabel)

    plt.xticks(CLIENT_LEVELS)

    if log_y:
        plt.yscale("log")

    plt.grid(True, alpha=0.3)
    plt.legend()
    plt.tight_layout()

    output = PLOT_DIR / filename

    plt.savefig(output, dpi=200)
    plt.close()

    print(f"[PLOT] {output}")


def main():

    df = load_a1_results()

    if df.empty:
        print("Nessun risultato A1 disponibile.")
        return

    # --------------------------------------------------
    # Salvataggio riepilogo
    # --------------------------------------------------

    summary_path = PLOT_DIR / "scalability-A1-summary.csv"

    df.to_csv(summary_path, index=False)

    print(f"\nSummary salvato in: {summary_path}")

    print("\n========== SUMMARY A1 ==========")
    print(df.to_string(index=False))

    # --------------------------------------------------
    # Throughput
    # --------------------------------------------------

    plot_metric(
        df,
        [
            ("throughput", "HTTP throughput"),
            ("attempt_throughput", "Attempt throughput"),
        ],
        "A1 - Throughput al crescere dei client",
        "Richieste al secondo",
        "A1-throughput.png",
    )

    # --------------------------------------------------
    # Latenza HTTP
    # --------------------------------------------------

    plot_metric(
        df,
        [
            ("http_mean_ms", "Mean"),
            ("http_p50_ms", "P50"),
            ("http_p95_ms", "P95"),
            ("http_p99_ms", "P99"),
        ],
        "A1 - Latenza HTTP",
        "Latenza (ms)",
        "A1-http-latency.png",
    )

    # --------------------------------------------------
    # Latenza autorizzazione
    # --------------------------------------------------

    plot_metric(
        df,
        [
            ("auth_mean_ms", "Mean"),
            ("auth_p50_ms", "P50"),
            ("auth_p95_ms", "P95"),
            ("auth_p99_ms", "P99"),
        ],
        "A1 - Latenza autorizzazione",
        "Latenza (ms)",
        "A1-authorization-latency.png",
    )

    # --------------------------------------------------
    # Distribuzione degli esiti
    # --------------------------------------------------

    plot_metric(
        df,
        [
            ("http_200_pct", "HTTP 200"),
            ("http_400_pct", "HTTP 400"),
            ("http_429_pct", "HTTP 429"),
            ("http_503_pct", "HTTP 503"),
            ("transport_errors_pct", "Transport errors"),
        ],
        "A1 - Distribuzione degli esiti",
        "Percentuale (%)",
        "A1-request-outcomes.png",
    )

    # --------------------------------------------------
    # Errori di trasporto
    # --------------------------------------------------

    plot_metric(
        df,
        [
            ("eof_errors", "EOF"),
            ("timeout_errors", "Timeout"),
            ("connection_errors", "Connection errors"),
            ("other_transport_errors", "Other"),
        ],
        "A1 - Errori di trasporto",
        "Numero di errori",
        "A1-transport-errors.png",
    )

    print("\nAnalisi completata.")
    print(f"Grafici disponibili in: {PLOT_DIR}")


if __name__ == "__main__":
    main()
