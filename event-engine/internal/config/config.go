package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config holds all configuration for the event engine service
type Config struct {
	// Server config
	HTTPPort string

	// Task Queue integration
	TaskQueueURL string

	// Pipeline config
	IngestBufferSize     int
	ValidationWorkers    int
	EnrichmentWorkers    int
	RuleWorkers          int
	PublishWorkers       int
	ProcessingTimeout    time.Duration
	ShutdownTimeout      time.Duration

	// Observability
	Environment string
	MetricsPort string
}

// LoadConfig loads configuration from environment variables
func LoadConfig() (*Config, error) {
	config := &Config{
		HTTPPort:             getEnvOrDefault("HTTP_PORT", "8081"),
		TaskQueueURL:         getEnvOrDefault("TASK_QUEUE_URL", "http://localhost:8080"),
		IngestBufferSize:     getEnvAsIntOrDefault("INGEST_BUFFER_SIZE", 1000),
		ValidationWorkers:    getEnvAsIntOrDefault("VALIDATION_WORKERS", 5),
		EnrichmentWorkers:    getEnvAsIntOrDefault("ENRICHMENT_WORKERS", 5),
		RuleWorkers:          getEnvAsIntOrDefault("RULE_WORKERS", 10),
		PublishWorkers:       getEnvAsIntOrDefault("PUBLISH_WORKERS", 5),
		ProcessingTimeout:    getEnvAsDurationOrDefault("PROCESSING_TIMEOUT", "30s"),
		ShutdownTimeout:      getEnvAsDurationOrDefault("SHUTDOWN_TIMEOUT", "30s"),
		Environment:          getEnvOrDefault("ENVIRONMENT", "development"),
		MetricsPort:          getEnvOrDefault("METRICS_PORT", "9091"),
	}

	// Validate required fields
	if config.TaskQueueURL == "" {
		return nil, fmt.Errorf("TASK_QUEUE_URL is required")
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
