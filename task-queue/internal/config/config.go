package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config holds all configuration for the task queue service
type Config struct {
	// Server config
	HTTPPort string

	// Database config
	DatabaseURL string

	// Worker config
	WorkerCount     int
	PollInterval    time.Duration
	JobTimeout      time.Duration
	ShutdownTimeout time.Duration

	// Observability
	Environment     string
	MetricsPort     string
}

// LoadConfig loads configuration from environment variables
func LoadConfig() (*Config, error) {
	config := &Config{
		HTTPPort:        getEnvOrDefault("HTTP_PORT", "8080"),
		DatabaseURL:     getEnvOrDefault("DATABASE_URL", ""),
		WorkerCount:     getEnvAsIntOrDefault("WORKER_COUNT", 10),
		PollInterval:    getEnvAsDurationOrDefault("POLL_INTERVAL", "1s"),
		JobTimeout:      getEnvAsDurationOrDefault("JOB_TIMEOUT", "5m"),
		ShutdownTimeout: getEnvAsDurationOrDefault("SHUTDOWN_TIMEOUT", "30s"),
		Environment:     getEnvOrDefault("ENVIRONMENT", "development"),
		MetricsPort:     getEnvOrDefault("METRICS_PORT", "9090"),
	}

	// Validate required fields
	if config.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}

	return config, nil
}

func getEnvOrDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvAsIntOrDefault(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intVal, err := strconv.Atoi(value); err == nil {
			return intVal
		}
	}
	return defaultValue
}

func getEnvAsDurationOrDefault(key string, defaultValue string) time.Duration {
	if value := os.Getenv(key); value != "" {
		if duration, err := time.ParseDuration(value); err == nil {
			return duration
		}
	}
	duration, _ := time.ParseDuration(defaultValue)
	return duration
}
