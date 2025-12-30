package config

import (
	"os"
	"strconv"
	"time"
)

// Config holds the application configuration
type Config struct {
	// Server settings
	ServerPort    string
	MetricsPort   string
	ReadTimeout   time.Duration
	WriteTimeout  time.Duration
	IdleTimeout   time.Duration
	Environment   string

	// WebSocket settings
	WSReadBufferSize   int
	WSWriteBufferSize  int
	WSHandshakeTimeout time.Duration
	WSPingInterval     time.Duration
	WSPongWait         time.Duration
	WSWriteWait        time.Duration
	WSMessageSizeLimit int64

	// Connection limits
	MaxConnections        int
	ConnectionBufferSize  int // Size of send buffer per connection
	SlowConsumerThreshold time.Duration

	// Broadcaster settings
	BroadcastWorkers    int
	BroadcastBufferSize int

	// Logging
	LogLevel string
}

// Load reads configuration from environment variables with defaults
func Load() *Config {
	return &Config{
		// Server
		ServerPort:   getEnv("SERVER_PORT", "8082"),
		MetricsPort:  getEnv("METRICS_PORT", "9092"),
		ReadTimeout:  getDuration("READ_TIMEOUT", 15*time.Second),
		WriteTimeout: getDuration("WRITE_TIMEOUT", 15*time.Second),
		IdleTimeout:  getDuration("IDLE_TIMEOUT", 60*time.Second),
		Environment:  getEnv("ENVIRONMENT", "development"),

		// WebSocket
		WSReadBufferSize:   getInt("WS_READ_BUFFER_SIZE", 1024),
		WSWriteBufferSize:  getInt("WS_WRITE_BUFFER_SIZE", 1024),
		WSHandshakeTimeout: getDuration("WS_HANDSHAKE_TIMEOUT", 10*time.Second),
		WSPingInterval:     getDuration("WS_PING_INTERVAL", 30*time.Second),
		WSPongWait:         getDuration("WS_PONG_WAIT", 60*time.Second),
		WSWriteWait:        getDuration("WS_WRITE_WAIT", 10*time.Second),
		WSMessageSizeLimit: getInt64("WS_MESSAGE_SIZE_LIMIT", 512*1024), // 512KB

		// Connection limits
		MaxConnections:        getInt("MAX_CONNECTIONS", 10000),
		ConnectionBufferSize:  getInt("CONNECTION_BUFFER_SIZE", 256), // Messages per connection
		SlowConsumerThreshold: getDuration("SLOW_CONSUMER_THRESHOLD", 5*time.Second),

		// Broadcaster
		BroadcastWorkers:    getInt("BROADCAST_WORKERS", 10),
		BroadcastBufferSize: getInt("BROADCAST_BUFFER_SIZE", 1000),

		// Logging
		LogLevel: getEnv("LOG_LEVEL", "info"),
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intValue, err := strconv.Atoi(value); err == nil {
			return intValue
		}
	}
	return defaultValue
}

func getInt64(key string, defaultValue int64) int64 {
	if value := os.Getenv(key); value != "" {
		if intValue, err := strconv.ParseInt(value, 10, 64); err == nil {
			return intValue
		}
	}
	return defaultValue
}

func getDuration(key string, defaultValue time.Duration) time.Duration {
	if value := os.Getenv(key); value != "" {
		if duration, err := time.ParseDuration(value); err == nil {
			return duration
		}
	}
	return defaultValue
}
