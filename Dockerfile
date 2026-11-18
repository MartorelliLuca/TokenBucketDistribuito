
# Fase di compilazione
FROM golang:1.25 AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG SERVICE

RUN CGO_ENABLED=0 GOOS=linux \
    go build -o /app/service ./cmd/${SERVICE}

# Fase di esecuzione
FROM alpine:3.22

WORKDIR /app

COPY --from=builder /app/service ./service

EXPOSE 8080
EXPOSE 50051

ENTRYPOINT ["./service"]
