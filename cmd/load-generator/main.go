package main

import (
	"context"
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

type Config struct {
	BaseURL      string
	Endpoint     string
	Clients      int
	Requests     int
	Timeout      time.Duration
	Output       string
	ClientPrefix string
}

type Result struct {
	ClientID             string
	RequestID            int
	StatusCode           int
	Latency              time.Duration
	AuthorizationLatency time.Duration
	AuthorizationValid   bool
	Error                string
	StartedAt            time.Time
	CompletedAt          time.Time
}

type Summary struct {
	TotalRequests int
	Completed     int
	Success       int
	Rejected      int
	Unexpected    int
	Errors        int

	AuthorizationMeasurements  int
	MissingAuthorizationHeader int

	AcceptedPercent float64
	RejectedPercent float64

	Throughput float64

	Mean time.Duration
	P50  time.Duration
	P95  time.Duration
	P99  time.Duration

	AuthorizationMean time.Duration
	AuthorizationP50  time.Duration
	AuthorizationP95  time.Duration
	AuthorizationP99  time.Duration

	TotalTime time.Duration
}

func main() {
	var cfg Config

	flag.StringVar(&cfg.BaseURL, "url", "http://localhost:8080", "Gateway base URL")
	flag.StringVar(&cfg.Endpoint, "endpoint", "/api/users", "HTTP endpoint")
	flag.IntVar(&cfg.Clients, "clients", 10, "Number of concurrent clients")
	flag.IntVar(&cfg.Requests, "requests", 100, "Requests per client")
	flag.DurationVar(&cfg.Timeout, "timeout", 10*time.Second, "HTTP request timeout")
	flag.StringVar(&cfg.Output, "output", "results.csv", "Output CSV file")
	flag.StringVar(&cfg.ClientPrefix, "prefix", "scalability-client", "Client ID prefix")
	flag.Parse()

	if err := validate(cfg); err != nil {
		fmt.Fprintln(os.Stderr, "Configuration error:", err)
		os.Exit(1)
	}

	results, elapsed, err := run(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Test failed:", err)
		os.Exit(1)
	}

	summary := summarize(results, elapsed)

	if err := writeCSV(cfg.Output, results); err != nil {
		fmt.Fprintln(os.Stderr, "Cannot write CSV:", err)
		os.Exit(1)
	}

	printSummary(cfg, summary)

	fmt.Printf("\nRaw results saved to: %s\n", cfg.Output)

	// A 429 is a valid HTTP result. It is not necessarily a test failure:
	// future burst tests intentionally expect rejected requests.
	if summary.Unexpected > 0 ||
		summary.Errors > 0 ||
		summary.MissingAuthorizationHeader > 0 {
		os.Exit(2)
	}
}

func validate(cfg Config) error {
	if cfg.BaseURL == "" {
		return errors.New("URL cannot be empty")
	}

	if cfg.Endpoint == "" || cfg.Endpoint[0] != '/' {
		return errors.New("endpoint must start with /")
	}

	if cfg.Clients <= 0 {
		return errors.New("clients must be greater than zero")
	}

	if cfg.Requests <= 0 {
		return errors.New("requests must be greater than zero")
	}

	if cfg.Timeout <= 0 {
		return errors.New("timeout must be positive")
	}

	if cfg.ClientPrefix == "" {
		return errors.New("client prefix cannot be empty")
	}

	if cfg.Output == "" {
		return errors.New("output filename cannot be empty")
	}

	return nil
}

func run(cfg Config) ([]Result, time.Duration, error) {
	transport := &http.Transport{
		MaxIdleConns:        cfg.Clients,
		MaxIdleConnsPerHost: cfg.Clients,
		MaxConnsPerHost:     cfg.Clients,
		IdleConnTimeout:     90 * time.Second,
	}

	client := &http.Client{
		Transport: transport,
		Timeout:   cfg.Timeout,
	}

	defer transport.CloseIdleConnections()

	total := cfg.Clients * cfg.Requests
	results := make([]Result, total)

	var completed atomic.Int64
	var wg sync.WaitGroup

	start := time.Now()

	for clientIndex := 0; clientIndex < cfg.Clients; clientIndex++ {
		wg.Add(1)

		go func(index int) {
			defer wg.Done()

			clientID := cfg.ClientPrefix + "-" + strconv.Itoa(index+1)

			for requestIndex := 0; requestIndex < cfg.Requests; requestIndex++ {
				result := sendRequest(
					client,
					cfg,
					clientID,
					requestIndex+1,
				)

				position := index*cfg.Requests + requestIndex
				results[position] = result

				completed.Add(1)
			}
		}(clientIndex)
	}

	wg.Wait()

	elapsed := time.Since(start)

	if int(completed.Load()) != total {
		return results, elapsed, fmt.Errorf(
			"completed %d requests, expected %d",
			completed.Load(),
			total,
		)
	}

	return results, elapsed, nil
}

func sendRequest(
	client *http.Client,
	cfg Config,
	clientID string,
	requestID int,
) Result {
	started := time.Now()

	result := Result{
		ClientID:  clientID,
		RequestID: requestID,
		StartedAt: started,
	}

	url := cfg.BaseURL + cfg.Endpoint

	req, err := http.NewRequestWithContext(
		context.Background(),
		http.MethodGet,
		url,
		nil,
	)
	if err != nil {
		result.Error = err.Error()
		result.CompletedAt = time.Now()
		result.Latency = result.CompletedAt.Sub(started)
		return result
	}

	req.Header.Set("X-Client-ID", clientID)

	resp, err := client.Do(req)
	if err != nil {
		result.Error = err.Error()
		result.CompletedAt = time.Now()
		result.Latency = result.CompletedAt.Sub(started)
		return result
	}

	result.StatusCode = resp.StatusCode

	// Read the authorization latency exactly once.
	// The Gateway reports this value in nanoseconds.
	value := resp.Header.Get("X-Authorization-Latency-Ns")

	if value == "" {
		result.Error = "missing X-Authorization-Latency-Ns header"
	} else {
		latencyNS, parseErr := strconv.ParseInt(value, 10, 64)

		if parseErr != nil {
			result.Error = "invalid authorization latency header: " + parseErr.Error()
		} else if latencyNS < 0 {
			result.Error = "negative authorization latency"
		} else {
			result.AuthorizationLatency = time.Duration(latencyNS)
			result.AuthorizationValid = true
		}
	}

	// Consume the response body so that the HTTP connection
	// can be reused by the transport.
	_, readErr := io.Copy(io.Discard, resp.Body)
	closeErr := resp.Body.Close()

	if readErr != nil {
		if result.Error == "" {
			result.Error = "response body read error: " + readErr.Error()
		}
	}

	if closeErr != nil {
		if result.Error == "" {
			result.Error = "response body close error: " + closeErr.Error()
		}
	}

	result.CompletedAt = time.Now()
	result.Latency = result.CompletedAt.Sub(started)

	return result
}

func summarize(results []Result, elapsed time.Duration) Summary {
	s := Summary{
		TotalRequests: len(results),
		TotalTime:     elapsed,
	}

	var totalLatency time.Duration
	var totalAuthorizationLatency time.Duration

	latencies := make([]time.Duration, 0, len(results))
	authorizationLatencies := make([]time.Duration, 0, len(results))

	for _, result := range results {
		if result.StatusCode == 0 {
			s.Errors++
			continue
		}

		s.Completed++

		switch result.StatusCode {
		case http.StatusOK:
			s.Success++

		case http.StatusTooManyRequests:
			s.Rejected++

		default:
			s.Unexpected++
		}

		// Only include complete HTTP exchanges in the HTTP latency metrics.
		if result.Error == "" {
			totalLatency += result.Latency
			latencies = append(latencies, result.Latency)
		} else {
			s.Errors++
		}

		if result.AuthorizationValid {
			s.AuthorizationMeasurements++
			totalAuthorizationLatency += result.AuthorizationLatency

			authorizationLatencies = append(
				authorizationLatencies,
				result.AuthorizationLatency,
			)
		} else {
			s.MissingAuthorizationHeader++
		}
	}

	if elapsed > 0 {
		s.Throughput = float64(s.Completed) / elapsed.Seconds()
	}

	// Percentages use all planned requests as denominator.
	if s.TotalRequests > 0 {
		s.AcceptedPercent =
			float64(s.Success) / float64(s.TotalRequests) * 100

		s.RejectedPercent =
			float64(s.Rejected) / float64(s.TotalRequests) * 100
	}

	if len(latencies) > 0 {
		s.Mean = totalLatency / time.Duration(len(latencies))

		sort.Slice(latencies, func(i, j int) bool {
			return latencies[i] < latencies[j]
		})

		s.P50 = percentile(latencies, 50)
		s.P95 = percentile(latencies, 95)
		s.P99 = percentile(latencies, 99)
	}

	if len(authorizationLatencies) > 0 {
		s.AuthorizationMean = totalAuthorizationLatency /
			time.Duration(len(authorizationLatencies))

		sort.Slice(authorizationLatencies, func(i, j int) bool {
			return authorizationLatencies[i] < authorizationLatencies[j]
		})

		s.AuthorizationP50 = percentile(authorizationLatencies, 50)
		s.AuthorizationP95 = percentile(authorizationLatencies, 95)
		s.AuthorizationP99 = percentile(authorizationLatencies, 99)
	}

	return s
}

func percentile(values []time.Duration, p int) time.Duration {
	if len(values) == 0 {
		return 0
	}

	index := (p*len(values)+99)/100 - 1

	if index < 0 {
		index = 0
	}

	if index >= len(values) {
		index = len(values) - 1
	}

	return values[index]
}

func writeCSV(filename string, results []Result) error {
	dir := filepath.Dir(filename)

	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	file, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer file.Close()

	writer := csv.NewWriter(file)

	header := []string{
		"client_id",
		"request_id",
		"status_code",
		"latency_ns",
		"authorization_latency_ns",
		"error",
		"started_at",
		"completed_at",
	}

	if err := writer.Write(header); err != nil {
		return err
	}

	for _, result := range results {
		record := []string{
			result.ClientID,
			strconv.Itoa(result.RequestID),
			strconv.Itoa(result.StatusCode),
			strconv.FormatInt(int64(result.Latency), 10),
			strconv.FormatInt(int64(result.AuthorizationLatency), 10),
			result.Error,
			result.StartedAt.Format(time.RFC3339Nano),
			result.CompletedAt.Format(time.RFC3339Nano),
		}

		if err := writer.Write(record); err != nil {
			return err
		}
	}

	writer.Flush()

	return writer.Error()
}

func printSummary(cfg Config, s Summary) {
	fmt.Println("\n========== SCALABILITY TEST ==========")

	fmt.Printf("Endpoint:                  %s\n", cfg.Endpoint)
	fmt.Printf("Concurrent clients:        %d\n", cfg.Clients)
	fmt.Printf("Requests per client:       %d\n", cfg.Requests)

	fmt.Println("--------------------------------------")

	fmt.Printf("Total requests:            %d\n", s.TotalRequests)
	fmt.Printf("Completed requests:        %d\n", s.Completed)
	fmt.Printf("HTTP 200:                  %d (%.2f%%)\n",
		s.Success, s.AcceptedPercent)
	fmt.Printf("HTTP 429:                  %d (%.2f%%)\n",
		s.Rejected, s.RejectedPercent)
	fmt.Printf("Unexpected status:         %d\n", s.Unexpected)
	fmt.Printf("Errors:                    %d\n", s.Errors)

	fmt.Println("--------------------------------------")

	fmt.Printf("Total execution time:      %s\n", s.TotalTime)
	fmt.Printf("Throughput:                %.2f req/s\n", s.Throughput)

	fmt.Println("--------------------------------------")

	fmt.Printf("HTTP mean latency:         %s\n", s.Mean)
	fmt.Printf("HTTP p50 latency:          %s\n", s.P50)
	fmt.Printf("HTTP p95 latency:          %s\n", s.P95)
	fmt.Printf("HTTP p99 latency:          %s\n", s.P99)

	fmt.Println("--------------------------------------")

	fmt.Printf("Authorization measurements: %d\n", s.AuthorizationMeasurements)
	fmt.Printf("Missing/invalid headers:    %d\n", s.MissingAuthorizationHeader)
	fmt.Printf("Authorization mean:         %s\n", s.AuthorizationMean)
	fmt.Printf("Authorization p50:          %s\n", s.AuthorizationP50)
	fmt.Printf("Authorization p95:          %s\n", s.AuthorizationP95)
	fmt.Printf("Authorization p99:          %s\n", s.AuthorizationP99)

	fmt.Println("======================================")
}
