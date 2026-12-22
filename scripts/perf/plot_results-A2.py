from pathlib import Path
import math
import pandas as pd
import matplotlib.pyplot as plt

RAW_DIR = Path("scripts/perf/results/raw")
PLOT_DIR = Path("scripts/perf/results/plots")
PLOT_DIR.mkdir(parents=True, exist_ok=True)

# A2: 100 client fissi; varia il numero di richieste per client.
REQUEST_LEVELS = [10, 100, 500, 1000, 10000, 100000]
CLIENTS = 100
NS_TO_MS = 1_000_000


def percentile(series, p):
    values = series.dropna().sort_values()
    if values.empty:
        return float("nan")
    rank = max(1, math.ceil((p / 100) * len(values)))
    return values.iloc[rank - 1]


def safe_percentage(value, total):
    return value / total * 100 if total else 0.0


def load_a2_results():
    summaries = []

    for requests_per_client in REQUEST_LEVELS:
        path = RAW_DIR / f"scalability-A2-{requests_per_client}.csv"
        if not path.exists():
            print(f"[SKIP] File non trovato: {path}")
            continue

        print(f"\\n[LOAD] {path}")
        df = pd.read_csv(path)

        required = {
            "status_code", "latency_ns", "authorization_latency_ns",
            "started_at", "completed_at",
        }
        missing = required - set(df.columns)
        if missing:
            print(f"[SKIP] Colonne mancanti: {missing}")
            continue

        df["status_code"] = pd.to_numeric(df["status_code"], errors="coerce")
        df["latency_ns"] = pd.to_numeric(df["latency_ns"], errors="coerce")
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

        status = df["status_code"]
        has_http = (
            status.notna() & status.ge(100) & status.le(599)
            & df["error"].eq("")
        )
        http_200 = has_http & status.eq(200)
        http_400 = has_http & status.eq(400)
        http_429 = has_http & status.eq(429)
        http_503 = has_http & status.eq(503)
        http_other = (
            has_http & ~http_200 & ~http_400 & ~http_429 & ~http_503
        )
        transport_error = (
            status.isna() | status.eq(0) | df["error"].ne("")
        )

        total = len(df)
        completed_http = int(has_http.sum())
        successful = int(http_200.sum())
        bad_request = int(http_400.sum())
        rejected = int(http_429.sum())
        server_errors = int(http_503.sum())
        other_http = int(http_other.sum())
        transport_errors = int(transport_error.sum())

        valid_http_latency = (
            has_http & df["latency_ns"].notna() & df["latency_ns"].ge(0)
        )
        http_ms = df.loc[valid_http_latency, "latency_ns"] / NS_TO_MS

        # --- Latenza HTTP: riuscite (200), fallite (non-200), tutte ---
        http_200_lat = (
            http_200 & df["latency_ns"].notna() & df["latency_ns"].ge(0)
        )
        http_failed_lat = (
            has_http & ~http_200 & df["latency_ns"].notna() & df["latency_ns"].ge(0)
        )
        http_all_lat = (
            has_http & df["latency_ns"].notna() & df["latency_ns"].ge(0)
        )

        http_200_ms    = df.loc[http_200_lat, "latency_ns"] / NS_TO_MS
        http_failed_ms = df.loc[http_failed_lat, "latency_ns"] / NS_TO_MS
        http_all_ms    = df.loc[http_all_lat, "latency_ns"] / NS_TO_MS

        # --- Latenza auth: stesso split ---
        auth_200_lat = (
            http_200
            & df["authorization_latency_ns"].notna()
            & df["authorization_latency_ns"].gt(0)
        )
        auth_failed_lat = (
            has_http & ~http_200
            & df["authorization_latency_ns"].notna()
            & df["authorization_latency_ns"].gt(0)
        )
        auth_all_lat = (
            has_http
            & df["authorization_latency_ns"].notna()
            & df["authorization_latency_ns"].gt(0)
        )

        auth_200_ms    = df.loc[auth_200_lat, "authorization_latency_ns"] / NS_TO_MS
        auth_failed_ms = df.loc[auth_failed_lat, "authorization_latency_ns"] / NS_TO_MS
        auth_all_ms    = df.loc[auth_all_lat, "authorization_latency_ns"] / NS_TO_MS   

        transport_messages = df.loc[transport_error, "error"]
        eof_errors = int(transport_messages.str.contains(
            r"\\bEOF\\b", case=False, regex=True
        ).sum())
        timeout_errors = int(transport_messages.str.contains(
            "timeout", case=False, regex=False
        ).sum())
        connection_errors = int(transport_messages.str.contains(
            r"connection refused|connection reset|broken pipe",
            case=False, regex=True
        ).sum())
        other_transport_errors = max(
            0, transport_errors - eof_errors - timeout_errors
            - connection_errors
        )

        start = df["started_at"].min()
        end = df["completed_at"].max()
        elapsed_seconds = (
            (end - start).total_seconds()
            if pd.notna(start) and pd.notna(end) else float("nan")
        )
        valid_elapsed = pd.notna(elapsed_seconds) and elapsed_seconds > 0
        throughput = (
            completed_http / elapsed_seconds if valid_elapsed else float("nan")
        )
        attempt_throughput = (
            total / elapsed_seconds if valid_elapsed else float("nan")
        )

        summary = {
            "requests_per_client": requests_per_client,
            "clients": CLIENTS,
            "expected_total": CLIENTS * requests_per_client,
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
            "http_200_pct": safe_percentage(successful, total),
            "http_400_pct": safe_percentage(bad_request, total),
            "http_429_pct": safe_percentage(rejected, total),
            "http_503_pct": safe_percentage(server_errors, total),
            "transport_errors_pct": safe_percentage(transport_errors, total),
            "throughput": throughput,
            "attempt_throughput": attempt_throughput,
            "elapsed_seconds": elapsed_seconds,
            "http_mean_ms": http_ms.mean(),
            "http_p50_ms": percentile(http_ms, 50),
            "http_p95_ms": percentile(http_ms, 95),
            "http_p99_ms": percentile(http_ms, 99),
            "ok_mean_ms":        http_200_ms.mean(),
            "ok_p50_ms":         percentile(http_200_ms, 50),
            "ok_p95_ms":         percentile(http_200_ms, 95),
            "ok_p99_ms":         percentile(http_200_ms, 99),
            "fail_mean_ms":      http_failed_ms.mean(),
            "fail_p50_ms":       percentile(http_failed_ms, 50),
            "fail_p95_ms":       percentile(http_failed_ms, 95),
            "fail_p99_ms":       percentile(http_failed_ms, 99),
            "all_mean_ms":       http_all_ms.mean(),
            "all_p50_ms":        percentile(http_all_ms, 50),
            "all_p95_ms":        percentile(http_all_ms, 95),
            "all_p99_ms":        percentile(http_all_ms, 99),
            "auth_ok_mean_ms":   auth_200_ms.mean(),
            "auth_ok_p50_ms":    percentile(auth_200_ms, 50),
            "auth_ok_p95_ms":    percentile(auth_200_ms, 95),
            "auth_ok_p99_ms":    percentile(auth_200_ms, 99),
            "auth_fail_mean_ms": auth_failed_ms.mean(),
            "auth_fail_p50_ms":  percentile(auth_failed_ms, 50),
            "auth_fail_p95_ms":  percentile(auth_failed_ms, 95),
            "auth_fail_p99_ms":  percentile(auth_failed_ms, 99),
            "auth_all_mean_ms":  auth_all_ms.mean(),
            "auth_all_p50_ms":   percentile(auth_all_ms, 50),
            "auth_all_p95_ms":   percentile(auth_all_ms, 95),
            "auth_all_p99_ms":   percentile(auth_all_ms, 99),   
        }
        summaries.append(summary)

        print(f"\n========== A2 - {requests_per_client} RICHIESTE/CLIENT ==========")
        print(f"Expected requests:    {CLIENTS * requests_per_client}")
        print(f"Total requests CSV:   {total}")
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
        print(f"Attempt throughput:   {attempt_throughput:.2f} req/s")
        print(f"HTTP OK   mean:       {summary['ok_mean_ms']:.3f} ms")
        print(f"HTTP OK   P50/P95/P99:{summary['ok_p50_ms']:.3f} / "
            f"{summary['ok_p95_ms']:.3f} / {summary['ok_p99_ms']:.3f} ms")
        print(f"HTTP FAIL mean:       {summary['fail_mean_ms']:.3f} ms")
        print(f"HTTP FAIL P50/P95/P99:{summary['fail_p50_ms']:.3f} / "
            f"{summary['fail_p95_ms']:.3f} / {summary['fail_p99_ms']:.3f} ms")
        print(f"HTTP ALL  mean:       {summary['all_mean_ms']:.3f} ms")
        print(f"HTTP ALL  P50/P95/P99:{summary['all_p50_ms']:.3f} / "
            f"{summary['all_p95_ms']:.3f} / {summary['all_p99_ms']:.3f} ms")
        print(f"Auth OK   mean:       {summary['auth_ok_mean_ms']:.3f} ms")
        print(f"Auth OK   P50/P95/P99:{summary['auth_ok_p50_ms']:.3f} / "
            f"{summary['auth_ok_p95_ms']:.3f} / {summary['auth_ok_p99_ms']:.3f} ms")
        print(f"Auth FAIL mean:       {summary['auth_fail_mean_ms']:.3f} ms")
        print(f"Auth FAIL P50/P95/P99:{summary['auth_fail_p50_ms']:.3f} / "
            f"{summary['auth_fail_p95_ms']:.3f} / {summary['auth_fail_p99_ms']:.3f} ms")
        print(f"Auth ALL  mean:       {summary['auth_all_mean_ms']:.3f} ms")
        print(f"Auth ALL  P50/P95/P99:{summary['auth_all_p50_ms']:.3f} / "
            f"{summary['auth_all_p95_ms']:.3f} / {summary['auth_all_p99_ms']:.3f} ms")   

    return pd.DataFrame(summaries)


def plot_metric(df, columns, title, ylabel, filename, log_y=False):
    plt.figure(figsize=(10, 6))
    plotted = False

    for column, label in columns:
        if column not in df or not df[column].notna().any():
            continue
        plt.plot(
            df["requests_per_client"], df[column],
            marker="o", linewidth=2, label=label
        )
        plotted = True

    if not plotted:
        plt.close()
        print(f"[SKIP PLOT] Nessun dato valido per {filename}")
        return

    plt.xscale("log")
    plt.title(title)
    plt.xlabel("Richieste per client (100 client concorrenti)")
    plt.ylabel(ylabel)
    plt.xticks(REQUEST_LEVELS, [f"{v:,}".replace(",", " ") for v in REQUEST_LEVELS])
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
    df = load_a2_results()
    if df.empty:
        print("Nessun risultato A2 disponibile.")
        return

    summary_path = PLOT_DIR / "scalability-A2-summary.csv"
    df.to_csv(summary_path, index=False)
    print(f"\\nSummary salvato in: {summary_path}")
    print("\\n========== SUMMARY A2 ==========")
    print(df.to_string(index=False))

    plot_metric(
        df,
        [("throughput", "HTTP throughput"),
         ("attempt_throughput", "Attempt throughput")],
        "A2 - Throughput al crescere delle richieste per client",
        "Richieste al secondo", "A2-throughput.png",
    )
    # --- HTTP Latency ---
    plot_metric(
        df,
        [("ok_mean_ms", "Mean"), ("ok_p50_ms", "P50"),
        ("ok_p95_ms", "P95"), ("ok_p99_ms", "P99")],
        "A2 - Latenza HTTP (riuscite 200)", "Latenza (ms)",
        "A2-http-latency-ok.png",
    )
    plot_metric(
        df,
        [("fail_mean_ms", "Mean"), ("fail_p50_ms", "P50"),
        ("fail_p95_ms", "P95"), ("fail_p99_ms", "P99")],
        "A2 - Latenza HTTP (fallite)", "Latenza (ms)",
        "A2-http-latency-fail.png",
    )
    plot_metric(
        df,
        [("all_mean_ms", "Mean"), ("all_p50_ms", "P50"),
        ("all_p95_ms", "P95"), ("all_p99_ms", "P99")],
        "A2 - Latenza HTTP (tutte)", "Latenza (ms)",
        "A2-http-latency-all.png",
    )

    # --- Auth Latency ---
    plot_metric(
        df,
        [("auth_ok_mean_ms", "Mean"), ("auth_ok_p50_ms", "P50"),
        ("auth_ok_p95_ms", "P95"), ("auth_ok_p99_ms", "P99")],
        "A2 - Latenza Auth (riuscite 200)", "Latenza (ms)",
        "A2-auth-latency-ok.png",
    )
    plot_metric(
        df,
        [("auth_fail_mean_ms", "Mean"), ("auth_fail_p50_ms", "P50"),
        ("auth_fail_p95_ms", "P95"), ("auth_fail_p99_ms", "P99")],
        "A2 - Latenza Auth (fallite)", "Latenza (ms)",
        "A2-auth-latency-fail.png",
    )
    plot_metric(
        df,
        [("auth_all_mean_ms", "Mean"), ("auth_all_p50_ms", "P50"),
        ("auth_all_p95_ms", "P95"), ("auth_all_p99_ms", "P99")],
        "A2 - Latenza Auth (tutte)", "Latenza (ms)",
        "A2-auth-latency-all.png",
    )   
    plot_metric(
        df,
        [("http_200_pct", "HTTP 200"), ("http_400_pct", "HTTP 400"),
         ("http_429_pct", "HTTP 429"), ("http_503_pct", "HTTP 503"),
         ("transport_errors_pct", "Transport errors")],
        "A2 - Distribuzione degli esiti", "Percentuale (%)",
        "A2-request-outcomes.png",
    )
    plot_metric(
        df,
        [("eof_errors", "EOF"), ("timeout_errors", "Timeout"),
         ("connection_errors", "Connection errors"),
         ("other_transport_errors", "Other")],
        "A2 - Errori di trasporto", "Numero di errori",
        "A2-transport-errors.png",
    )

    print("\\nAnalisi A2 completata.")
    print(f"Grafici disponibili in: {PLOT_DIR}")


if __name__ == "__main__":
    main()
