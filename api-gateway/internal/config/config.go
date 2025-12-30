package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds the application configuration
type Config struct {
	// Server settings
	ServerPort   string
	MetricsPort  string
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	IdleTimeout  time.Duration
	Environment  string

	// Authentication
	JWTSecret           string
	JWTExpirationHours  int
	APIKeyHeaderName    string
	EnableAuthentication bool

	// Rate limiting
	EnableRateLimiting     bool
	RateLimitPerMinute     int
	RateLimitBurst         int
	RedisAddr              string
	RedisPassword          string
	RedisDB                int

	// Service endpoints
	TaskQueueURL     string
	EventEngineURL   string
	WebSocketURL     string

	// Proxy settings
	ProxyTimeout        time.Duration
	MaxIdleConns        int
	IdleConnTimeout     time.Duration
	EnableCircuitBreaker bool
	CircuitBreakerThreshold int
	CircuitBreakerTimeout   time.Duration

	// CORS
	EnableCORS       bool
	CORSAllowOrigins []string
	CORSAllowMethods []string
	CORSAllowHeaders []string

	// Logging
	LogLevel string
}

// Load reads configuration from environment variables with defaults
func Load() *Config {
	return &Config{
		// Server
		ServerPort:   getEnv("SERVER_PORT", "8080"),
		MetricsPort:  getEnv("METRICS_PORT", "9090"),
		ReadTimeout:  getDuration("READ_TIMEOUT", 30*time.Second),
		WriteTimeout: getDuration("WRITE_TIMEOUT", 30*time.Second),
		IdleTimeout:  getDuration("IDLE_TIMEOUT", 120*time.Second),
		Environment:  getEnv("ENVIRONMENT", "development"),

		// Authentication
		JWTSecret:            getEnv("JWT_SECRET", "your-secret-key-change-in-production"),
		JWTExpirationHours:   getInt("JWT_EXPIRATION_HOURS", 24),
		APIKeyHeaderName:     getEnv("API_KEY_HEADER_NAME", "X-API-Key"),
		EnableAuthentication: getBool("ENABLE_AUTHENTICATION", true),

		// Rate limiting
		EnableRateLimiting: getBool("ENABLE_RATE_LIMITING", true),
		RateLimitPerMinute: getInt("RATE_LIMIT_PER_MINUTE", 60),
		RateLimitBurst:     getInt("RATE_LIMIT_BURST", 10),
		RedisAddr:          getEnv("REDIS_ADDR", "localhost:6379"),
		RedisPassword:      getEnv("REDIS_PASSWORD", ""),
		RedisDB:            getInt("REDIS_DB", 0),

		// Service endpoints
		TaskQueueURL:   getEnv("TASK_QUEUE_URL", "http://localhost:8080"),
		EventEngineURL: getEnv("EVENT_ENGINE_URL", "http://localhost:8081"),
		WebSocketURL:   getEnv("WEBSOCKET_URL", "ws://localhost:8082"),

		// Proxy settings
		ProxyTimeout:            getDuration("PROXY_TIMEOUT", 30*time.Second),
		MaxIdleConns:            getInt("MAX_IDLE_CONNS", 100),
		IdleConnTimeout:         getDuration("IDLE_CONN_TIMEOUT", 90*time.Second),
		EnableCircuitBreaker:    getBool("ENABLE_CIRCUIT_BREAKER", true),
		CircuitBreakerThreshold: getInt("CIRCUIT_BREAKER_THRESHOLD", 5),
		CircuitBreakerTimeout:   getDuration("CIRCUIT_BREAKER_TIMEOUT", 60*time.Second),

		// CORS
		EnableCORS:       getBool("ENABLE_CORS", true),
		CORSAllowOrigins: getSlice("CORS_ALLOW_ORIGINS", []string{"*"}),
		CORSAllowMethods: getSlice("CORS_ALLOW_METHODS", []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"}),
		CORSAllowHeaders: getSlice("CORS_ALLOW_HEADERS", []string{"Content-Type", "Authorization", "X-API-Key", "X-Trace-ID"}),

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

func getBool(key string, defaultValue bool) bool {
	if value := os.Getenv(key); value != "" {
		if boolValue, err := strconv.ParseBool(value); err == nil {
			return boolValue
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

func getSlice(key string, defaultValue []string) []string {
	if value := os.Getenv(key); value != "" {
		return strings.Split(value, ",")
	}
	return defaultValue
}
