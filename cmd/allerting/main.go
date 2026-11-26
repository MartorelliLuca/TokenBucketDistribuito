package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/MartorelliLuca/TokenBucketDistribuito/internal/alerting"
)

func getEnv(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}

func getIntEnv(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}

	parsed, err := strconv.Atoi(value)
	if err != nil {
		log.Fatalf("Invalid value for %s: %v", key, err)
	}

	return parsed
}

func getDurationEnv(key, fallback string) time.Duration {
	value := getEnv(key, fallback)

	duration, err := time.ParseDuration(value)
	if err != nil {
		log.Fatalf("Invalid duration for %s: %v", key, err)
	}

	return duration
}

func main() {
	rabbitMQURL := getEnv(
		"RABBITMQ_URL",
		"amqp://tokenapp:tokenpass@localhost:5672/",
	)

	queueName := getEnv("RABBITMQ_QUEUE", "token_exhausted")

	threshold := getIntEnv("ALERT_THRESHOLD", 5)
	window := getDurationEnv("ALERT_WINDOW", "1m")
	cooldown := getDurationEnv("ALERT_COOLDOWN", "1m")

	service, err := alerting.NewAlertService(
		threshold,
		window,
		cooldown,
	)
	if err != nil {
		log.Fatalf("Creating alert service: %v", err)
	}

	consumer, err := alerting.NewRabbitMQConsumer(
		rabbitMQURL,
		queueName,
		service,
	)
	if err != nil {
		log.Fatalf("Creating RabbitMQ consumer: %v", err)
	}
	defer func() {
		if err := consumer.Close(); err != nil {
			log.Printf("Closing RabbitMQ consumer: %v", err)
		}
	}()

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	log.Printf("Alert Service started")
	log.Printf("Consuming queue: %s", queueName)
	log.Printf(
		"Alert configuration: threshold=%d, window=%s, cooldown=%s",
		threshold,
		window,
		cooldown,
	)

	if err := consumer.Start(ctx); err != nil {
		log.Fatalf("RabbitMQ consumer stopped: %v", err)
	}

	log.Println("Alert Service stopped")
}
