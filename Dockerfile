
# ==========================================
# STAGE 1: SVILUPPO
# ==========================================
FROM golang:1.26 AS development

WORKDIR /workspace

# Il codice verrà montato da Docker Compose.
# Le dipendenze saranno conservate nel volume go-modules.
CMD ["go", "run", "./cmd/manager"]


# ==========================================
# STAGE 2: COMPILAZIONE PRODUZIONE
# ==========================================
FROM golang:1.26 AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG SERVICE

RUN CGO_ENABLED=0 GOOS=linux \
    go build -o /app/service ./cmd/${SERVICE}


# ==========================================
# STAGE 3: ESECUZIONE PRODUZIONE
# ==========================================
FROM alpine:3.22 AS production

WORKDIR /app

COPY --from=builder /app/service ./service

EXPOSE 8080
EXPOSE 50051

ENTRYPOINT ["./service"]
