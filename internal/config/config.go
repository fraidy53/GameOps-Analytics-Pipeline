package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	HTTPAddr        string
	KafkaBrokers    []string
	KafkaTopic      string
	PublishTimeout  time.Duration
	ShutdownTimeout time.Duration
	MaxBodyBytes    int64
	MaxInflight     int
}

func Load() (Config, error) {
	publishTimeout, err := duration("PUBLISH_TIMEOUT", 5*time.Second)
	if err != nil {
		return Config{}, err
	}
	shutdownTimeout, err := duration("SHUTDOWN_TIMEOUT", 10*time.Second)
	if err != nil {
		return Config{}, err
	}
	maxBodyBytes, err := integer("MAX_BODY_BYTES", 1<<20)
	if err != nil || maxBodyBytes < 1 {
		return Config{}, fmt.Errorf("MAX_BODY_BYTES must be a positive integer")
	}
	maxInflight, err := integer("MAX_INFLIGHT_REQUESTS", 256)
	if err != nil || maxInflight < 1 {
		return Config{}, fmt.Errorf("MAX_INFLIGHT_REQUESTS must be a positive integer")
	}

	brokers := strings.Split(get("KAFKA_BROKERS", "kafka:9092"), ",")
	for i := range brokers {
		brokers[i] = strings.TrimSpace(brokers[i])
		if brokers[i] == "" {
			return Config{}, fmt.Errorf("KAFKA_BROKERS contains an empty broker")
		}
	}

	return Config{
		HTTPAddr:        get("HTTP_ADDR", ":8080"),
		KafkaBrokers:    brokers,
		KafkaTopic:      get("KAFKA_TOPIC", "game-logs"),
		PublishTimeout:  publishTimeout,
		ShutdownTimeout: shutdownTimeout,
		MaxBodyBytes:    int64(maxBodyBytes),
		MaxInflight:     maxInflight,
	}, nil
}

func get(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func duration(key string, fallback time.Duration) (time.Duration, error) {
	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(value)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration", key)
	}
	return parsed, nil
}

func integer(key string, fallback int) (int, error) {
	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer", key)
	}
	return parsed, nil
}
