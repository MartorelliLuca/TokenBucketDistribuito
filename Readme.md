# Distributed Token Bucket

A distributed rate-limiting system based on the **Token Bucket algorithm**, implemented in Go. The system provides HTTP request authorization through multiple distributed gRPC managers, shared Redis storage, and asynchronous notifications through RabbitMQ.

## Architecture

The system is composed of the following services:

- **Nginx** – entry point and reverse proxy, exposed on port `8080`.
- **Gateway** – stateless HTTP services that receive client requests and authorize them through the distributed token bucket system.
- **Manager** – gRPC services responsible for token bucket operations.
- **Redis** – shared persistent storage for token bucket state.
- **RabbitMQ** – message broker used to publish token exhaustion events.
- **Alerting Service** – consumes token exhaustion events.
- **gRPC Client** – command-line client for interacting with the managers.
- **Load Generator** – generates HTTP traffic and collects performance measurements.

### Request flow

1. A client sends an HTTP request to Nginx, including the `X-Client-ID` header.
2. Nginx forwards the request to one of the Gateway instances.
3. The Gateway selects the responsible Manager using a deterministic hash of the client ID.
4. The Gateway sends a synchronous gRPC request to the selected Manager.
5. The Manager performs the token bucket operation using Redis.
6. The Gateway returns the HTTP response based on the authorization result.
7. When a bucket is exhausted, an event can be published to RabbitMQ and processed by the Alerting Service.

### Manager selection

Managers are selected using **FNV-1a 64-bit hashing**:

- The client ID is hashed.
- The resulting hash is mapped to a Manager using modulo the number of available Managers.
- The same client ID maps to the same Manager as long as the Manager list and its ordering remain unchanged.

This provides deterministic client-to-manager assignment.

## Requirements

- Go (version specified in `go.mod`)
- Docker
- Docker Compose

## Getting started

Clone the repository:

```bash
git clone https://github.com/MartorelliLuca/TokenBucketDistribuito.git
cd TokenBucketDistribuito
```

Start the distributed system using my startup script:

```bash
chmod +x scripts/up.sh
./scripts/up.sh
```

Check the running services:

```bash
docker compose ps
```

The HTTP entry point is available at:

```text
http://localhost:8080
```

## HTTP API

All requests must include the `X-Client-ID` header.

| Method | Endpoint        | Token cost |
|--------|-----------------|------------|
| GET    | `/api/users`    |      1     |
| GET    | `/api/products` |      2     |
| POST   | `/api/orders`   |      5     |

Example:

```bash
curl -i \
  -H "X-Client-ID: client-1" \
  http://localhost:8080/api/users
```

A request that cannot be authorized because the bucket does not contain enough tokens receives:

```text
HTTP 429 Too Many Requests
```

## Token Bucket storage and usage

Bucket state is stored in Redis using a hash associated with each client:

```text
bucket:<clientID>
```

The stored state includes:

- Capacity
- Current number of tokens
- Refill amount
- Refill period
- Last refill timestamp
- Refill remainder

Redis operations use `WATCH` and `MULTI/EXEC` to handle concurrent modifications through optimistic concurrency control.

### Creating buckets

Buckets can be created with or without token refill.

The following example creates 10 buckets, each with a capacity of 100 tokens and no refill:

```bash
for i in $(seq 1 10); do
  docker compose exec -T --index 1 gateway \
    go run ./cmd/grpc-client create \
    --client-id "example-$i" \
    --capacity 100 \
    --refill-amount 0 \
    --refill-period 1s || {
      echo "Failed to create bucket example-$i. Stopping."
      exit 1
    }
done
```

Each bucket must be created successfully. If one operation fails, the loop stops so the problem can be investigated before proceeding.

To verify that all buckets have been initialized correctly, inspect their token counts in Redis:

```bash
for i in $(seq 1 10); do
  echo "Client example-$i:"
  docker compose exec -T redis redis-cli \
    HGET "bucket:example-$i" tokens
done
```

All ten buckets should initially contain `100` tokens.

### Testing buckets without refill

To test token consumption, use the load generator to send 100 requests for each client.

Since `/api/users` costs 1 token per request and refill is disabled, each bucket should be exhausted after 100 successful requests.

```bash
./bin/load-generator \
  --url http://localhost:8080 \
  --endpoint /api/users \
  --clients 10 \
  --requests 100 \
  --prefix example \
  --output scripts/perf/results/raw/example-no-refill.csv
```

After the test, inspect the bucket states:

```bash
for i in $(seq 1 10); do
  echo "Client example-$i:"
  docker compose exec -T redis redis-cli \
    HGET "bucket:example-$i" tokens
done
```

The expected result is `0` tokens for every bucket, assuming all 100 requests per client were successfully authorized.

Any additional request should be rejected with HTTP `429 Too Many Requests`, because no tokens are available and the buckets cannot refill.

For example:

```bash
curl -i \
  -H "X-Client-ID: example-1" \
  http://localhost:8080/api/users
```

### Testing buckets with refill

The following example creates a bucket with a capacity of 10 tokens and a refill rate of 2 tokens every 5 seconds:

```bash
docker compose exec -T --index 1 gateway \
  go run ./cmd/grpc-client create \
  --client-id example-refill \
  --capacity 10 \
  --refill-amount 2 \
  --refill-period 5s
```

Check its initial state:

```bash
docker compose exec -T redis redis-cli \
  HGET bucket:example-refill tokens
```

Consume tokens by sending requests:

```bash
for i in $(seq 1 10); do
  curl -s -o /dev/null -w "Request $i: HTTP %{http_code}\n" \
    -H "X-Client-ID: example-refill" \
    http://localhost:8080/api/users
done
```

After consuming the initial tokens, wait for the refill period:

```bash
sleep 5
```

Send another request:

```bash
curl -i \
  -H "X-Client-ID: example-refill" \
  http://localhost:8080/api/users
```

The request should be authorized after the bucket has refilled, provided that the refill interval has elapsed and the bucket has not already been consumed by another request.

Inspect the updated state:

```bash
docker compose exec -T redis redis-cli \
  HGETALL bucket:example-refill
```

The bucket should contain the updated token count and refill metadata.

### Running scalability tests

The load generator can also be used to evaluate the system under increasing concurrency and workload.

For example, the following command runs a test with 10 concurrent clients, each issuing 100 requests:

```bash
./bin/load-generator \
  --url http://localhost:8080 \
  --endpoint /api/users \
  --clients 10 \
  --requests 100 \
  --prefix scalability-A1-10 \
  --output scripts/perf/results/raw/scalability-A1-10.csv
```

The generated CSV file contains request-level measurements, including HTTP status codes, HTTP latency, and authorization latency.

Raw benchmark results are stored under:

```text
scripts/perf/results/raw/
```


## Stopping the system

Stop the containers:

```bash
docker compose down
```

To also remove persistent Docker volumes:

```bash
docker compose down -v
```

**Warning:** removing volumes also deletes persisted Redis data.