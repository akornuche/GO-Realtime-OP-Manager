package middleware

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"github.com/enterprise/api-gateway/internal/auth"
	"github.com/enterprise/api-gateway/internal/domain"
	"github.com/enterprise/api-gateway/internal/observability"
	"github.com/enterprise/api-gateway/internal/ratelimit"
	"go.uber.org/zap"
)

// contextKey is a custom type for context keys
type contextKey string

const (
	// Context keys
	ContextKeyUser      contextKey = "user"
	ContextKeyTraceID   contextKey = "trace_id"
	ContextKeyRequestID contextKey = "request_id"
)

// AuthMiddleware handles authentication
func AuthMiddleware(jwtManager *auth.JWTManager, apiKeyManager *auth.APIKeyManager, logger *zap.Logger, enabled bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Skip authentication if disabled
			if !enabled {
				next.ServeHTTP(w, r)
				return
			}

			// Skip for health and metrics endpoints
			if r.URL.Path == "/health" || r.URL.Path == "/metrics" {
				next.ServeHTTP(w, r)
				return
			}

			var user *domain.User
			var authType string

			// Try JWT authentication first
			authHeader := r.Header.Get("Authorization")
			if strings.HasPrefix(authHeader, "Bearer ") {
				token := strings.TrimPrefix(authHeader, "Bearer ")
				claims, err := jwtManager.ValidateToken(token)
				if err == nil {
					user = jwtManager.ExtractUser(claims)
					authType = "jwt"
				} else {
					logger.Warn("JWT validation failed", zap.Error(err))
					observability.AuthRequestsTotal.WithLabelValues("jwt", "failure").Inc()
					respondError(w, "Invalid or expired token", http.StatusUnauthorized)
					return
				}
			}

			// Try API key authentication if JWT failed
			if user == nil {
				apiKey := r.Header.Get("X-API-Key")
				if apiKey != "" {
					var err error
					user, err = apiKeyManager.ValidateAPIKey(apiKey)
					if err == nil {
						authType = "apikey"
					} else {
						logger.Warn("API key validation failed", zap.Error(err))
						observability.AuthRequestsTotal.WithLabelValues("apikey", "failure").Inc()
						respondError(w, "Invalid API key", http.StatusUnauthorized)
						return
					}
				}
			}

			// No valid authentication provided
			if user == nil {
				observability.AuthRequestsTotal.WithLabelValues("none", "failure").Inc()
				respondError(w, "Authentication required", http.StatusUnauthorized)
				return
			}

			// Record successful authentication
			observability.AuthRequestsTotal.WithLabelValues(authType, "success").Inc()

			// Add user to context
			ctx := context.WithValue(r.Context(), ContextKeyUser, user)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RateLimitMiddleware handles rate limiting
func RateLimitMiddleware(limiter ratelimit.RateLimiter, logger *zap.Logger, enabled bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Skip if disabled
			if !enabled {
				next.ServeHTTP(w, r)
				return
			}

			// Skip for health and metrics
			if r.URL.Path == "/health" || r.URL.Path == "/metrics" {
				next.ServeHTTP(w, r)
				return
			}

			// Get user from context (if authenticated)
			var key string
			if user, ok := r.Context().Value(ContextKeyUser).(*domain.User); ok {
				key = "user:" + user.ID
			} else {
				// Use IP address for unauthenticated requests
				key = "ip:" + getClientIP(r)
			}

			// Check rate limit
			allowed, err := limiter.Allow(r.Context(), key)
			if err != nil {
				logger.Error("rate limit check failed", zap.Error(err))
				// Fail open - allow the request
				next.ServeHTTP(w, r)
				return
			}

			if !allowed {
				logger.Warn("rate limit exceeded", zap.String("key", key))
				w.Header().Set("X-RateLimit-Limit", "60")
				w.Header().Set("X-RateLimit-Remaining", "0")
				respondError(w, "Rate limit exceeded", http.StatusTooManyRequests)
				return
			}

			// Get remaining quota
			remaining, _ := limiter.GetRemaining(r.Context(), key)
			w.Header().Set("X-RateLimit-Limit", "60")
			w.Header().Set("X-RateLimit-Remaining", string(rune(remaining)))

			next.ServeHTTP(w, r)
		})
	}
}

// LoggingMiddleware logs HTTP requests
func LoggingMiddleware(logger *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()

			// Get or generate trace ID
			traceID := r.Header.Get("X-Trace-ID")
			if traceID == "" {
				traceID = generateID()
			}

			// Generate request ID
			requestID := generateID()

			// Add to context
			ctx := r.Context()
			ctx = context.WithValue(ctx, ContextKeyTraceID, traceID)
			ctx = context.WithValue(ctx, ContextKeyRequestID, requestID)

			// Add to response headers
			w.Header().Set("X-Trace-ID", traceID)
			w.Header().Set("X-Request-ID", requestID)

			// Wrap response writer to capture status code
			rw := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}

			logger.Info("request started",
				zap.String("method", r.Method),
				zap.String("path", r.URL.Path),
				zap.String("remote_addr", r.RemoteAddr),
				zap.String("trace_id", traceID),
				zap.String("request_id", requestID),
			)

			next.ServeHTTP(rw, r.WithContext(ctx))

			duration := time.Since(start)

			logger.Info("request completed",
				zap.String("method", r.Method),
				zap.String("path", r.URL.Path),
				zap.Int("status", rw.statusCode),
				zap.Duration("duration", duration),
				zap.String("trace_id", traceID),
				zap.String("request_id", requestID),
			)

			// Record metrics
			observability.RequestsTotal.WithLabelValues(r.Method, r.URL.Path, string(rune(rw.statusCode))).Inc()
			observability.RequestDuration.WithLabelValues(r.Method, r.URL.Path).Observe(duration.Seconds())
		})
	}
}

// RecoveryMiddleware recovers from panics
func RecoveryMiddleware(logger *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if err := recover(); err != nil {
					logger.Error("panic recovered",
						zap.Any("error", err),
						zap.String("path", r.URL.Path),
						zap.String("method", r.Method),
					)

					respondError(w, "Internal server error", http.StatusInternalServerError)
				}
			}()

			next.ServeHTTP(w, r)
		})
	}
}

// CORSMiddleware handles CORS
func CORSMiddleware(allowedOrigins, allowedMethods, allowedHeaders []string, enabled bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !enabled {
				next.ServeHTTP(w, r)
				return
			}

			origin := r.Header.Get("Origin")
			if origin != "" {
				// Check if origin is allowed
				allowed := false
				for _, o := range allowedOrigins {
					if o == "*" || o == origin {
						allowed = true
						break
					}
				}

				if allowed {
					w.Header().Set("Access-Control-Allow-Origin", origin)
					w.Header().Set("Access-Control-Allow-Methods", strings.Join(allowedMethods, ", "))
					w.Header().Set("Access-Control-Allow-Headers", strings.Join(allowedHeaders, ", "))
					w.Header().Set("Access-Control-Allow-Credentials", "true")
					w.Header().Set("Access-Control-Max-Age", "3600")
				}
			}

			// Handle preflight requests
			if r.Method == "OPTIONS" {
				w.WriteHeader(http.StatusOK)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// responseWriter wraps http.ResponseWriter to capture status code
type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

// Helper functions

func generateID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func getClientIP(r *http.Request) string {
	// Check X-Forwarded-For header
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		ips := strings.Split(xff, ",")
		return strings.TrimSpace(ips[0])
	}

	// Check X-Real-IP header
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return xri
	}

	// Use RemoteAddr
	ip := r.RemoteAddr
	if colon := strings.LastIndex(ip, ":"); colon != -1 {
		ip = ip[:colon]
	}

	return ip
}

func respondError(w http.ResponseWriter, message string, statusCode int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	w.Write([]byte(`{"error":"` + message + `"}`))
}
