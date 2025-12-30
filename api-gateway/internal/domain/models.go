package domain

import (
	"time"
)

// User represents an authenticated user
type User struct {
	ID       string
	Email    string
	Role     string
	APIKey   string
	IsActive bool
}

// AuthContext holds authentication information
type AuthContext struct {
	User      *User
	Token     string
	TokenType string // "jwt" or "apikey"
	ExpiresAt time.Time
}

// ServiceStatus represents the health status of a backend service
type ServiceStatus struct {
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	Healthy   bool      `json:"healthy"`
	Latency   int64     `json:"latency_ms"`
	Error     string    `json:"error,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

// GatewayHealth represents the overall gateway health
type GatewayHealth struct {
	Status    string          `json:"status"`
	Version   string          `json:"version"`
	Timestamp time.Time       `json:"timestamp"`
	Services  []ServiceStatus `json:"services"`
}

// RateLimitInfo holds rate limiting information
type RateLimitInfo struct {
	UserID    string
	IP        string
	Limit     int
	Remaining int
	ResetAt   time.Time
}

// CircuitBreakerState represents the state of a circuit breaker
type CircuitBreakerState int

const (
	CircuitBreakerClosed CircuitBreakerState = iota
	CircuitBreakerOpen
	CircuitBreakerHalfOpen
)

// ErrorResponse represents an API error response
type ErrorResponse struct {
	Error     string    `json:"error"`
	Code      string    `json:"code,omitempty"`
	TraceID   string    `json:"trace_id,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

// LoginRequest represents a login request
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// LoginResponse represents a login response
type LoginResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
	User      User      `json:"user"`
}

// APIKeyRequest represents an API key generation request
type APIKeyRequest struct {
	UserID      string `json:"user_id"`
	Description string `json:"description"`
}

// APIKeyResponse represents an API key generation response
type APIKeyResponse struct {
	APIKey    string    `json:"api_key"`
	UserID    string    `json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
}

// SystemHealth represents the overall system health
type SystemHealth struct {
	Status    string            `json:"status"`
	Services  []ServiceHealth   `json:"services"`
	Queue     QueueHealth       `json:"queue"`
	Events    EventHealth       `json:"events"`
	Realtime  RealtimeHealth    `json:"realtime"`
	Timestamp time.Time         `json:"timestamp"`
}

// ServiceHealth represents the health of an individual service
type ServiceHealth struct {
	Name     string `json:"name"`
	URL      string `json:"url"`
	Healthy  bool   `json:"healthy"`
	Latency  int64  `json:"latency_ms"`
	Error    string `json:"error,omitempty"`
}

// QueueHealth represents task queue health metrics
type QueueHealth struct {
	PendingJobs   int `json:"pending_jobs"`
	FailedJobs    int `json:"failed_jobs"`
	ActiveWorkers int `json:"active_workers"`
}

// EventHealth represents event processing health metrics
type EventHealth struct {
	IngestRatePerSec int `json:"ingest_rate_per_sec"`
}

// RealtimeHealth represents WebSocket/real-time health metrics
type RealtimeHealth struct {
	ActiveConnections int `json:"active_connections"`
}
